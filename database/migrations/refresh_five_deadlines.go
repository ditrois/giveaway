package migrations

import (
	"context"

	"go.laravel.com/db"
)

// Explicit owner request, 2027-01-01 15:17:59 UTC: refresh these five old
// missing-deadline publications for 72 hours, still capped at announcement -24h.
// Freeze the request instant, never deployment time or subsequent edits/restarts.
// Keep original creation, official dates, rules, results and account history.
func refreshFiveTemporaryWindows(ctx context.Context) error {
	columns, err := db.Select[struct{ Name string }](ctx, `PRAGMA table_info(giveaways)`)
	if err != nil {
		return err
	}
	found := false
	for _, col := range columns {
		found = found || col.Name == "temporary_deadline_base_unix"
	}
	if !found {
		if _, err := db.Exec(ctx, `ALTER TABLE giveaways ADD COLUMN temporary_deadline_base_unix INTEGER
			CHECK(temporary_deadline_base_unix > 0)`); err != nil {
			return err
		}
	}
	for _, target := range []struct {
		id     int64
		source string
	}{
		{94, "https://www.instagram.com/p/Dg9l4dwlImi/"},
		{90, "https://www.instagram.com/p/DhJ-mWZpvPJ/"},
		{75, "https://www.instagram.com/p/DgpH2I0mJo8/"},
		{66, "https://www.instagram.com/p/Dg7MsQkHHTE/"},
		{11, "https://www.instagram.com/p/DhLAB9HGH-m/"},
	} {
		if _, err := db.Exec(ctx, `UPDATE giveaways SET temporary_deadline_base_unix=1798816679,revision=revision+1
			WHERE id=? AND source_url=? AND platform='instagram' AND status='open' AND deleted_at IS NULL
			AND ends_at='' AND deadline_unix IS NULL AND temporary_deadline_base_unix IS NULL`, target.id, target.source); err != nil {
			return err
		}
	}
	return nil
}
