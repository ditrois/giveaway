package migrations

import (
	"context"

	"go.laravel.com/db"
)

// The owner requested activation of the missing-deadline records in the
// verified 100-program import (IDs 669–768). Do not activate other discoveries,
// known-date drafts, closed programmes, archives or trash. No official dates,
// rules, results, labels, account settings or completions are changed.
func activateNewDiscovery(ctx context.Context) error {
	_, err := db.Exec(ctx, `UPDATE giveaways SET status='open',revision=revision+1
		WHERE id BETWEEN 669 AND 768 AND status='draft' AND deleted_at IS NULL
		AND ends_at='' AND deadline_unix IS NULL
		AND source_url LIKE 'https://www.instagram.com/%'`)
	return err
}
