package actions

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
)

// An explicit closed/announced status also covers older records without a deadline.
const resultRecordable = `g.deleted_at IS NULL AND
	(g.status IN ('closed','announced') OR (g.status IN ('open','archived') AND g.deadline_unix <= ?))`

// Only the queue is schedule-gated. Known results can still be recorded manually
// for an ended programme, including one with no recorded dates.
const resultDue = `CASE WHEN g.announced_at<>'' THEN g.announced_unix ELSE g.deadline_unix+86400 END`

// The shared research queue requires a due schedule and a completed team entry.
const resultEligible = resultRecordable + ` AND (` + resultDue + `)<=? AND
	(EXISTS(SELECT 1 FROM giveaway_tasks t WHERE t.giveaway_id=g.id AND t.completed_at IS NOT NULL)
	OR EXISTS(SELECT 1 FROM giveaway_account_tasks t WHERE t.giveaway_id=g.id AND t.completed_at IS NOT NULL))`

var ErrResultIneligible = errors.New("Program belum berakhir atau tidak tersedia untuk pencatatan hasil.")

type ResultTask struct {
	ID                                                                       int64
	Title, Organizer, SourceURL, EndsAt, TimeZone, WinnerDetails, ResultsURL string
	State, TeamOutcome                                                       string
	MemberCount                                                              int
	Participants                                                             []ResultParticipant `db:"-"`
	AnnouncedAt                                                              string
	AnnouncedUnix, DeadlineUnix                                              *int64
}

func (t ResultTask) Deadline() string  { return (models.Giveaway{EndsAt: t.EndsAt}).Deadline() }
func (t ResultTask) StateName() string { return (models.GiveawayResult{State: t.State}).StateName() }
func (t ResultTask) OutcomeName() string {
	return (models.GiveawayResult{TeamOutcome: t.TeamOutcome}).OutcomeName()
}
func (t ResultTask) WinnerCheckDisplay() string {
	return (models.Giveaway{AnnouncedAt: t.AnnouncedAt, AnnouncedUnix: t.AnnouncedUnix, DeadlineUnix: t.DeadlineUnix, TimeZone: t.TimeZone}).WinnerCheckDisplay()
}

type ResultCount struct {
	State string
	Total int
}

func ResultTasks(ctx context.Context, state string, page int) ([]ResultTask, int, []ResultCount, error) {
	now := date.Now(ctx).Unix()
	counts, err := db.Select[ResultCount](ctx, `SELECT COALESCE(r.state,'pending') AS state,count(*) AS total
		FROM giveaways g LEFT JOIN giveaway_results r ON r.giveaway_id=g.id WHERE `+resultEligible+` GROUP BY COALESCE(r.state,'pending')`, now, now)
	if err != nil {
		return nil, 0, nil, err
	}
	total := 0
	for _, count := range counts {
		if state == "all" || state == count.State || (state == "outstanding" && (count.State == "pending" || count.State == "waiting")) {
			total += count.Total
		}
	}
	where := ""
	args := []any{now, now}
	if state == "outstanding" {
		where = ` AND COALESCE(r.state,'pending') IN ('pending','waiting')`
	} else if state != "all" {
		where = ` AND COALESCE(r.state,'pending')=?`
		args = append(args, state)
	}
	args = append(args, models.PageSize, (models.ClampPage(page, total)-1)*models.PageSize)
	rows, err := db.Select[ResultTask](ctx, `SELECT g.id,g.title,g.organizer,g.source_url,g.ends_at,g.time_zone,g.winner_details,g.results_url,g.announced_at,g.announced_unix,g.deadline_unix,
		COALESCE(r.state,'pending') AS state,COALESCE(r.team_outcome,'unknown') AS team_outcome,
		(SELECT count(*) FROM (SELECT t.member FROM giveaway_tasks t WHERE t.giveaway_id=g.id AND t.completed_at IS NOT NULL
		UNION SELECT a.member FROM giveaway_account_tasks t JOIN social_accounts a ON a.id=t.account_id WHERE t.giveaway_id=g.id AND t.completed_at IS NOT NULL)) AS member_count
		FROM giveaways g LEFT JOIN giveaway_results r ON r.giveaway_id=g.id WHERE `+resultEligible+where+`
		ORDER BY (`+resultDue+`),g.deadline_unix IS NULL,g.deadline_unix,g.id LIMIT ? OFFSET ?`, args...)
	if err == nil {
		err = loadResultParticipants(ctx, rows)
	}
	return rows, total, counts, err
}

func loadResultParticipants(ctx context.Context, rows []ResultTask) error {
	ids := make([]int64, 0, len(rows))
	indexes := make(map[int64]int, len(rows))
	for i, row := range rows {
		ids = append(ids, row.ID)
		indexes[row.ID] = i
	}
	participants, err := completedResultParticipants(ctx, ids)
	if err != nil {
		return err
	}
	for _, participant := range participants {
		i := indexes[participant.GiveawayID]
		rows[i].Participants = append(rows[i].Participants, participant)
	}
	return nil
}

func ResultEligible(ctx context.Context, id int64) (bool, error) {
	n, err := db.SelectOne[int](ctx, `SELECT count(*) FROM giveaways g WHERE g.id=? AND `+resultRecordable, id, date.Now(ctx).Unix())
	return n == 1, err
}

func FindResult(ctx context.Context, id int64) (models.GiveawayResult, error) {
	r, err := db.SelectOne[models.GiveawayResult](ctx, `SELECT state,team_outcome,notes,checked_by,checked_at FROM giveaway_results WHERE giveaway_id=?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return models.GiveawayResult{State: "pending", TeamOutcome: "unknown"}, nil
	}
	return r, err
}

type ResultParticipant struct {
	GiveawayID               int64
	Member, Handle, Platform string
	CompletedAt              int64
}

func (p ResultParticipant) MemberName() string {
	return (models.GiveawayResult{CheckedBy: p.Member}).CheckerName()
}
func (p ResultParticipant) PlatformName() string {
	return (models.Giveaway{Platform: p.Platform}).PlatformName()
}

func ResultParticipants(ctx context.Context, id int64) ([]ResultParticipant, error) {
	return completedResultParticipants(ctx, []int64{id})
}

func completedResultParticipants(ctx context.Context, ids []int64) ([]ResultParticipant, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids)*2)
	for range 2 {
		for _, id := range ids {
			args = append(args, id)
		}
	}
	// Include archived accounts and old member-level completions: history must not disappear.
	// Load all accounts for the visible page in one query, rather than querying per card.
	return db.Select[ResultParticipant](ctx, `SELECT t.giveaway_id,a.member,a.handle,a.platform,t.completed_at FROM giveaway_account_tasks t
		JOIN social_accounts a ON a.id=t.account_id WHERE t.giveaway_id IN (`+placeholders+`) AND t.completed_at IS NOT NULL
		UNION ALL SELECT giveaway_id,member,'' AS handle,'' AS platform,completed_at FROM giveaway_tasks
		WHERE giveaway_id IN (`+placeholders+`) AND completed_at IS NOT NULL
		ORDER BY giveaway_id,member,platform,handle`, args...)
}

type ResultInput struct {
	Revision      int64  `json:"revision"`
	State         string `json:"state"`
	ResultsURL    string `json:"results_url"`
	WinnerDetails string `json:"winner_details"`
	TeamOutcome   string `json:"team_outcome"`
	Notes         string `json:"notes"`
	// Omission by an older form preserves the schedule; a submitted blank clears it.
	AnnouncedAt validation.Sometimes[*string] `json:"announced_at"`
}

func (f ResultInput) AnnouncementValue() string {
	if f.AnnouncedAt.Value == nil {
		return ""
	}
	return *f.AnnouncedAt.Value
}

func ValidateResultSchedule(g models.Giveaway, f ResultInput) []string {
	if !f.AnnouncedAt.Present {
		return nil
	}
	if _, err := models.ParseAnnouncement(f.AnnouncementValue(), g.TimeZone, g.DeadlineUnix); err != nil {
		return []string{err.Error()}
	}
	return nil
}

func ValidateResult(f ResultInput) (ResultInput, []string) {
	f.ResultsURL, f.WinnerDetails, f.Notes = strings.TrimSpace(f.ResultsURL), strings.TrimSpace(f.WinnerDetails), strings.TrimSpace(f.Notes)
	var problems []string
	if !HasOption(models.ResultStates(), f.State) {
		problems = append(problems, "Pilih status pemeriksaan yang valid.")
	}
	if !HasOption(models.TeamOutcomes(), f.TeamOutcome) {
		problems = append(problems, "Pilih hasil tim yang valid.")
	}
	if len(f.ResultsURL) > 2048 || len(f.WinnerDetails) > 4000 || len(f.Notes) > 4000 {
		problems = append(problems, "Tautan maksimal 2.048 karakter; daftar pemenang dan catatan masing-masing maksimal 4.000 karakter.")
	}
	if f.ResultsURL != "" {
		u, err := NormalizeURL(f.ResultsURL)
		if err != nil || len(u) > 2048 {
			problems = append(problems, "Tautan bukti harus berupa URL HTTP atau HTTPS yang valid.")
		} else {
			f.ResultsURL = u
		}
	}
	if f.State == "recorded" && (f.ResultsURL == "" || f.WinnerDetails == "") {
		problems = append(problems, "Isi nama/akun pemenang dan tautan bukti pengumuman sebelum menandai pemenang dicatat.")
	}
	if f.State == "unavailable" && f.Notes == "" {
		problems = append(problems, "Jelaskan mengapa hasil tidak tersedia pada catatan pemeriksaan.")
	}
	if f.State != "recorded" && f.TeamOutcome != "unknown" {
		problems = append(problems, "Hasil tim hanya dapat ditentukan setelah pemenang dicatat.")
	}
	return f, problems
}

func SaveResult(ctx context.Context, id int64, member string, f ResultInput) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		eligible, err := ResultEligible(ctx, id)
		if err != nil {
			return err
		}
		if !eligible {
			return ErrResultIneligible
		}
		g, err := db.SelectOne[models.Giveaway](ctx, `SELECT revision,announced_at,announced_unix,time_zone,deadline_unix FROM giveaways WHERE id=?`, id)
		if err != nil {
			return err
		}
		if g.Revision != f.Revision {
			return ErrStale
		}
		if f.AnnouncedAt.Present {
			g.AnnouncedAt = f.AnnouncementValue()
			g.AnnouncedUnix, err = models.ParseAnnouncement(g.AnnouncedAt, g.TimeZone, g.DeadlineUnix)
			if err != nil {
				return err
			}
		}
		now := date.Now(ctx)
		result, err := db.Exec(ctx, `UPDATE giveaways SET results_url=?,winner_details=?,announced_at=?,announced_unix=?,revision=revision+1,updated_at=?
			WHERE id=? AND revision=? AND deleted_at IS NULL`, f.ResultsURL, f.WinnerDetails, g.AnnouncedAt, g.AnnouncedUnix, now.UTC(), id, f.Revision)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrStale
		}
		_, err = db.Exec(ctx, `INSERT INTO giveaway_results(giveaway_id,state,team_outcome,notes,checked_by,checked_at) VALUES(?,?,?,?,?,?)
			ON CONFLICT(giveaway_id) DO UPDATE SET state=excluded.state,team_outcome=excluded.team_outcome,notes=excluded.notes,checked_by=excluded.checked_by,checked_at=excluded.checked_at`,
			id, f.State, f.TeamOutcome, f.Notes, member, now.Unix())
		return err
	})
}
