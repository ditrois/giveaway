package migrations

import (
	"context"
	"fmt"
	"time"
	_ "time/tzdata"

	"go.laravel.com/db"
)

func tasks(ctx context.Context) error {
	for _, query := range []string{
		`ALTER TABLE giveaways ADD COLUMN starts_unix INTEGER`,
		`CREATE TABLE giveaway_tasks (
			member TEXT NOT NULL CHECK(member IN ('jyo','devi','prema','ersa')),
			giveaway_id INTEGER NOT NULL REFERENCES giveaways(id) ON DELETE CASCADE,
			completed_at INTEGER,
			PRIMARY KEY(member, giveaway_id)
		)`,
		`CREATE INDEX giveaway_tasks_giveaway ON giveaway_tasks(giveaway_id)`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			return err
		}
	}
	type window struct {
		ID                 int64
		StartsAt, TimeZone string
	}
	for after := int64(0); ; {
		rows, err := db.Select[window](ctx, `SELECT id,starts_at,time_zone FROM giveaways WHERE id>? AND starts_at != '' ORDER BY id LIMIT 500`, after)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, row := range rows {
			loc, err := time.LoadLocation(row.TimeZone)
			if err != nil {
				return fmt.Errorf("giveaway %d: cannot backfill start time: %w", row.ID, err)
			}
			start, err := time.ParseInLocation("2006-01-02T15:04", row.StartsAt, loc)
			if err != nil {
				return fmt.Errorf("giveaway %d: cannot backfill start time: %w", row.ID, err)
			}
			if _, err := db.Exec(ctx, `UPDATE giveaways SET starts_unix=? WHERE id=?`, start.Unix(), row.ID); err != nil {
				return err
			}
			after = row.ID
		}
	}
}
