package migrations

import (
	"context"

	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

func announcementSchedule(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE giveaways ADD COLUMN announced_unix INTEGER`); err != nil {
		return err
	}
	for after := int64(0); ; {
		rows, err := db.Select[models.Giveaway](ctx, `SELECT id,announced_at,time_zone,deadline_unix FROM giveaways
			WHERE id>? AND announced_at<>'' ORDER BY id LIMIT 500`, after)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, g := range rows {
			after = g.ID
			n, err := models.ParseAnnouncement(g.AnnouncedAt, g.TimeZone, g.DeadlineUnix)
			if err != nil {
				// Preserve malformed legacy text without guessing a date or using a
				// false fallback. Such rows remain outside the due-date queue.
				continue
			}
			if _, err := db.Exec(ctx, `UPDATE giveaways SET announced_unix=? WHERE id=?`, n, g.ID); err != nil {
				return err
			}
		}
	}
}
