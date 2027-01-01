package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var ErrInactiveGiveaway = errors.New("Program ini sudah tidak ada di daftar tugas aktif Anda atau pilihan akunnya telah berubah. Muat ulang daftar tugas.")

const activeWindow = `g.deleted_at IS NULL AND g.status='open' AND (` + taskDeadlineSQL + `)>? AND (g.starts_at='' OR g.starts_unix<=?)`
const matchingAccount = `a.member=? AND a.platform=g.platform AND a.archived_at IS NULL`
const accountEligible = `NOT EXISTS (SELECT 1 FROM account_task_exclusions e WHERE e.account_id=a.id AND e.task_effort=g.task_effort)`
const noMatchingAccounts = `NOT EXISTS (SELECT 1 FROM social_accounts a WHERE ` + matchingAccount + `)`

type Task struct {
	ID                                                                                       int64
	Revision                                                                                 int64
	CategoryID                                                                               *int64
	Title, Organizer, SourceURL, Platform, EndsAt, TimeZone, EntrySteps, Region, Eligibility string
	PrizeValue                                                                               string
	WinnerCount, EstimatedPrizeIDR, RequiredFollowCount                                      *int64
	TaskEffort                                                                               string
	CreatedAt                                                                                time.Time
	AnnouncedAt                                                                              string
	DeadlineUnix, AnnouncedUnix                                                              *int64
	TemporaryDeadlineBaseUnix                                                                *int64
	CompletedAt                                                                              *int64
	Accounts                                                                                 []AccountTask `db:"-"`
}

type AccountTask struct {
	ID          int64
	Handle      string
	CompletedAt *int64
}

func (t Task) deadlineModel() models.Giveaway {
	return models.Giveaway{EndsAt: t.EndsAt, DeadlineUnix: t.DeadlineUnix, CreatedAt: t.CreatedAt,
		AnnouncedAt: t.AnnouncedAt, AnnouncedUnix: t.AnnouncedUnix, TimeZone: t.TimeZone,
		TemporaryDeadlineBaseUnix: t.TemporaryDeadlineBaseUnix}
}
func (t Task) Deadline() string       { return t.deadlineModel().Deadline() }
func (t Task) DeadlineNotice() string { return t.deadlineModel().DeadlineNotice() }
func (t Task) RegionKey() string {
	return models.TaskRegion(t.Region, t.Title, t.Eligibility, t.EntrySteps)
}
func (t Task) TotalPrize() *int64 {
	return models.TotalPrizeIDR(t.EstimatedPrizeIDR, t.PrizeValue, t.WinnerCount)
}
func (t Task) FollowCount() *int64 {
	return models.RequiredFollows(t.RequiredFollowCount, t.EntrySteps)
}
func (t Task) PrizeKey() string  { return models.PrizeBucket(t.TotalPrize()) }
func (t Task) WinnerKey() string { return models.WinnerBucket(t.WinnerCount) }
func (t Task) FollowKey() string { return models.FollowBucket(t.FollowCount()) }
func (t Task) MetricSummary() string {
	var parts []string
	if n := t.TotalPrize(); n != nil {
		digits := fmt.Sprint(*n)
		for i := len(digits) - 3; i > 0; i -= 3 {
			digits = digits[:i] + "." + digits[i:]
		}
		parts = append(parts, "Estimasi total hadiah: Rp"+digits)
	}
	if t.WinnerCount != nil {
		parts = append(parts, fmt.Sprintf("%d pemenang", *t.WinnerCount))
	}
	if n := t.FollowCount(); n != nil {
		parts = append(parts, fmt.Sprintf("%d akun wajib diikuti", *n))
	}
	return strings.Join(parts, " · ")
}
func (t Task) PlatformName() string { return (models.Giveaway{Platform: t.Platform}).PlatformName() }
func (t Task) EntryParts() []models.EntryPart {
	return (models.Giveaway{EntrySteps: t.EntrySteps, Platform: t.Platform}).EntryParts()
}
func (t Task) AccountPlatformName() string {
	if t.Platform == "instagram" {
		return "IG"
	}
	return t.PlatformName()
}

func (t Task) Done() bool {
	if len(t.Accounts) == 0 {
		return t.CompletedAt != nil
	}
	return t.CompletedAccounts() == len(t.Accounts)
}

func (t Task) CompletedAccounts() int {
	n := 0
	for _, a := range t.Accounts {
		if a.CompletedAt != nil {
			n++
		}
	}
	return n
}

func (t Task) Social() bool { return HasOption(models.SocialPlatforms(), t.Platform) }

func ActiveTasks(ctx context.Context, member string) ([]Task, error) {
	now := date.Now(ctx).Unix()
	type row struct {
		Task
		AccountID          *int64
		Handle             string
		AccountCompletedAt *int64
	}
	rows, err := db.Select[row](ctx, `SELECT g.id,g.revision,g.category_id,g.title,g.organizer,g.source_url,g.platform,g.ends_at,g.time_zone,g.entry_steps,g.task_effort,g.region,g.eligibility,g.prize_value,g.winner_count,g.estimated_prize_idr,g.required_follow_count,g.created_at,g.deadline_unix,g.announced_at,g.announced_unix,g.temporary_deadline_base_unix,t.completed_at,
		a.id AS account_id, coalesce(a.handle,'') AS handle, act.completed_at AS account_completed_at
		FROM giveaways g LEFT JOIN giveaway_tasks t ON t.giveaway_id=g.id AND t.member=?
		LEFT JOIN social_accounts a ON `+matchingAccount+` AND `+accountEligible+`
		LEFT JOIN giveaway_account_tasks act ON act.giveaway_id=g.id AND act.account_id=a.id
		WHERE `+activeWindow+` AND (a.id IS NOT NULL OR `+noMatchingAccounts+`)
		ORDER BY (`+taskDeadlineSQL+`), g.id, a.handle_key, a.id`, member, member, now, now, member)
	if err != nil {
		return nil, err
	}
	var tasks []Task
	for _, row := range rows {
		if len(tasks) == 0 || tasks[len(tasks)-1].ID != row.ID {
			tasks = append(tasks, row.Task)
		}
		if row.AccountID != nil {
			t := &tasks[len(tasks)-1]
			t.Accounts = append(t.Accounts, AccountTask{ID: *row.AccountID, Handle: row.Handle, CompletedAt: row.AccountCompletedAt})
		}
	}
	return tasks, nil
}

func SetTaskDone(ctx context.Context, member string, id int64, accountID int64, done bool) error {
	now := date.Now(ctx).Unix()
	var completedAt *int64
	if done {
		completedAt = &now
	}
	const keepFirstCompletion = `completed_at=CASE WHEN excluded.completed_at IS NULL THEN NULL
		ELSE COALESCE(completed_at,excluded.completed_at) END`
	var result sql.Result
	var err error
	if accountID > 0 {
		result, err = db.Exec(ctx, `INSERT INTO giveaway_account_tasks(account_id,giveaway_id,completed_at)
			SELECT a.id,g.id,? FROM giveaways g JOIN social_accounts a ON a.id=?
			WHERE `+matchingAccount+` AND g.id=? AND `+activeWindow+` AND `+accountEligible+`
			ON CONFLICT(account_id,giveaway_id) DO UPDATE SET `+keepFirstCompletion, completedAt, accountID, member, id, now, now)
	} else {
		result, err = db.Exec(ctx, `INSERT INTO giveaway_tasks(member,giveaway_id,completed_at)
			SELECT ?,g.id,? FROM giveaways g WHERE g.id=? AND `+activeWindow+`
			AND `+noMatchingAccounts+`
			ON CONFLICT(member,giveaway_id) DO UPDATE SET `+keepFirstCompletion, member, completedAt, id, now, now, member)
	}
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrInactiveGiveaway
	}
	return nil
}
