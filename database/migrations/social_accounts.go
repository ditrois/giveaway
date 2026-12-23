package migrations

import (
	"context"
	"go.laravel.com/db"
)

func socialAccounts(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE TABLE social_accounts (
			id INTEGER PRIMARY KEY,
			member TEXT NOT NULL CHECK(member IN ('jyo','devi','prema','ersa')),
			platform TEXT NOT NULL CHECK(platform IN ('instagram','tiktok','facebook','youtube','x')),
			handle TEXT NOT NULL,
			handle_key TEXT NOT NULL,
			archived_at INTEGER,
			UNIQUE(member, platform, handle_key)
		)`,
		`CREATE INDEX social_accounts_active ON social_accounts(member,platform,id) WHERE archived_at IS NULL`,
		`CREATE TABLE giveaway_account_tasks (
			account_id INTEGER NOT NULL REFERENCES social_accounts(id),
			giveaway_id INTEGER NOT NULL REFERENCES giveaways(id) ON DELETE CASCADE,
			completed_at INTEGER,
			PRIMARY KEY(account_id,giveaway_id)
		)`,
		`CREATE INDEX giveaway_account_tasks_giveaway ON giveaway_account_tasks(giveaway_id)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
