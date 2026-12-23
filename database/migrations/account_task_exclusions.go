package migrations

import (
	"context"

	"go.laravel.com/db"
)

func accountTaskExclusions(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE account_task_exclusions (
		account_id INTEGER NOT NULL REFERENCES social_accounts(id) ON DELETE CASCADE,
		task_effort TEXT NOT NULL CHECK(task_effort IN ('','basic','form','story','video')),
		PRIMARY KEY(account_id,task_effort)
	)`)
	return err
}
