package actions

import (
	"context"
	"errors"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var ErrInactiveGiveaway = errors.New("Program ini sudah tidak ada di daftar tugas aktif Anda.")

const activeWindow = `g.status='open' AND g.deadline_unix>? AND (g.starts_at='' OR g.starts_unix<=?)`

type Task struct {
	ID                                                                  int64
	Title, Organizer, SourceURL, Platform, EndsAt, TimeZone, EntrySteps string
	CompletedAt                                                         *int64
}

func (t Task) Deadline() string     { return (models.Giveaway{EndsAt: t.EndsAt}).Deadline() }
func (t Task) PlatformName() string { return (models.Giveaway{Platform: t.Platform}).PlatformName() }

func ActiveTasks(ctx context.Context, member string) ([]Task, error) {
	now := date.Now(ctx).Unix()
	return db.Select[Task](ctx, `SELECT g.id,g.title,g.organizer,g.source_url,g.platform,g.ends_at,g.time_zone,g.entry_steps, t.completed_at
		FROM giveaways g LEFT JOIN giveaway_tasks t ON t.giveaway_id=g.id AND t.member=?
		WHERE `+activeWindow+` ORDER BY g.deadline_unix, g.id`, member, now, now)
}

func SetTaskDone(ctx context.Context, member string, id int64, done bool) error {
	now := date.Now(ctx).Unix()
	var completedAt *int64
	if done {
		completedAt = &now
	}
	result, err := db.Exec(ctx, `INSERT INTO giveaway_tasks(member,giveaway_id,completed_at)
		SELECT ?,g.id,? FROM giveaways g WHERE g.id=? AND `+activeWindow+`
		ON CONFLICT(member,giveaway_id) DO UPDATE SET completed_at=CASE
			WHEN excluded.completed_at IS NULL THEN NULL
			ELSE COALESCE(giveaway_tasks.completed_at,excluded.completed_at) END`, member, completedAt, id, now, now)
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
