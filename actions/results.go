package actions

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

// An explicit closed/announced status also covers older records without a deadline.
const resultRecordable = `g.deleted_at IS NULL AND
	(g.status IN ('closed','announced') OR (g.status IN ('open','archived') AND g.deadline_unix <= ?))`

// The shared research queue requires at least one completed entry from any member.
const resultEligible = resultRecordable + ` AND
	(EXISTS(SELECT 1 FROM giveaway_tasks t WHERE t.giveaway_id=g.id AND t.completed_at IS NOT NULL)
	OR EXISTS(SELECT 1 FROM giveaway_account_tasks t WHERE t.giveaway_id=g.id AND t.completed_at IS NOT NULL))`

var ErrResultIneligible = errors.New("Program belum berakhir atau tidak tersedia untuk pencatatan hasil.")

type ResultTask struct {
	ID                                                                       int64
	Title, Organizer, SourceURL, EndsAt, TimeZone, WinnerDetails, ResultsURL string
	State, TeamOutcome                                                       string
	MemberCount                                                              int
}

func (t ResultTask) Deadline() string  { return (models.Giveaway{EndsAt: t.EndsAt}).Deadline() }
func (t ResultTask) StateName() string { return (models.GiveawayResult{State: t.State}).StateName() }
func (t ResultTask) OutcomeName() string {
	return (models.GiveawayResult{TeamOutcome: t.TeamOutcome}).OutcomeName()
}

type ResultCount struct {
	State string
	Total int
}

func ResultTasks(ctx context.Context, state string, page int) ([]ResultTask, int, []ResultCount, error) {
	now := date.Now(ctx).Unix()
	counts, err := db.Select[ResultCount](ctx, `SELECT COALESCE(r.state,'pending') AS state,count(*) AS total
		FROM giveaways g LEFT JOIN giveaway_results r ON r.giveaway_id=g.id WHERE `+resultEligible+` GROUP BY COALESCE(r.state,'pending')`, now)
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
	args := []any{now}
	if state == "outstanding" {
		where = ` AND COALESCE(r.state,'pending') IN ('pending','waiting')`
	} else if state != "all" {
		where = ` AND COALESCE(r.state,'pending')=?`
		args = append(args, state)
	}
	args = append(args, models.PageSize, (models.ClampPage(page, total)-1)*models.PageSize)
	rows, err := db.Select[ResultTask](ctx, `SELECT g.id,g.title,g.organizer,g.source_url,g.ends_at,g.time_zone,g.winner_details,g.results_url,
		COALESCE(r.state,'pending') AS state,COALESCE(r.team_outcome,'unknown') AS team_outcome,
		(SELECT count(*) FROM (SELECT t.member FROM giveaway_tasks t WHERE t.giveaway_id=g.id AND t.completed_at IS NOT NULL
		UNION SELECT a.member FROM giveaway_account_tasks t JOIN social_accounts a ON a.id=t.account_id WHERE t.giveaway_id=g.id AND t.completed_at IS NOT NULL)) AS member_count
		FROM giveaways g LEFT JOIN giveaway_results r ON r.giveaway_id=g.id WHERE `+resultEligible+where+`
		ORDER BY g.deadline_unix IS NULL,g.deadline_unix,g.id LIMIT ? OFFSET ?`, args...)
	return rows, total, counts, err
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
	// Include archived accounts and old member-level completions: history must not disappear.
	return db.Select[ResultParticipant](ctx, `SELECT a.member,a.handle,a.platform,t.completed_at FROM giveaway_account_tasks t
		JOIN social_accounts a ON a.id=t.account_id WHERE t.giveaway_id=? AND t.completed_at IS NOT NULL
		UNION ALL SELECT member,'' AS handle,'' AS platform,completed_at FROM giveaway_tasks WHERE giveaway_id=? AND completed_at IS NOT NULL
		ORDER BY member,platform,handle`, id, id)
}

type ResultInput struct {
	Revision      int64  `json:"revision"`
	State         string `json:"state"`
	ResultsURL    string `json:"results_url"`
	WinnerDetails string `json:"winner_details"`
	TeamOutcome   string `json:"team_outcome"`
	Notes         string `json:"notes"`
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
		now := date.Now(ctx)
		result, err := db.Exec(ctx, `UPDATE giveaways SET results_url=?,winner_details=?,revision=revision+1,updated_at=?
			WHERE id=? AND revision=? AND deleted_at IS NULL`, f.ResultsURL, f.WinnerDetails, now.UTC(), id, f.Revision)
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
