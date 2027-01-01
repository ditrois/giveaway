package migrations

import (
	"context"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

var All = []db.Migration{
	{Name: "0001_01_01_000001_create_users", Run: users},
	{Name: "0001_01_01_000002_create_sessions", Run: session.CreateTable},
	{Name: "0001_01_01_000003_create_cache", Run: cache.CreateTables},
	{Name: "0001_01_01_000004_create_catalogue", Run: catalogue},
	{Name: "0001_01_01_000005_create_tasks", Run: tasks},
	{Name: "0001_01_01_000006_translate_categories", Run: translateCategories},
	{Name: "0001_01_01_000007_create_social_accounts", Run: socialAccounts},
	{Name: "0001_01_01_000008_add_task_effort", Run: taskEffort},
	{Name: "0001_01_01_000009_add_account_task_exclusions", Run: accountTaskExclusions},
	{Name: "0001_01_01_000010_add_giveaway_soft_deletes", Run: giveawaySoftDeletes},
	{Name: "0001_01_01_000011_create_link_inbox", Run: linkInbox},
	{Name: "0001_01_01_000012_add_task_metrics", Run: taskMetrics},
	{Name: "0001_01_01_000013_create_giveaway_results", Run: giveawayResults},
	{Name: "0001_01_01_000014_add_announcement_schedule", Run: announcementSchedule},
	{Name: "0001_01_01_000015_activate_new_discovery", Run: activateNewDiscovery},
	{Name: "0001_01_01_000016_refresh_five_temporary_windows", Run: refreshFiveTemporaryWindows},
}

func giveawayResults(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE giveaway_results (
		giveaway_id INTEGER PRIMARY KEY REFERENCES giveaways(id) ON DELETE CASCADE,
		state TEXT NOT NULL CHECK(state IN ('pending','waiting','recorded','unavailable')),
		team_outcome TEXT NOT NULL CHECK(team_outcome IN ('unknown','won','not_won')),
		notes TEXT NOT NULL,
		checked_by TEXT NOT NULL CHECK(checked_by IN ('jyo','devi','prema','ersa')),
		checked_at INTEGER NOT NULL
	)`)
	return err
}

func taskMetrics(ctx context.Context) error {
	for _, query := range []string{
		`ALTER TABLE giveaways ADD COLUMN estimated_prize_idr INTEGER CHECK(estimated_prize_idr > 0 AND estimated_prize_idr <= 9000000000000000)`,
		`ALTER TABLE giveaways ADD COLUMN required_follow_count INTEGER CHECK(required_follow_count >= 0 AND required_follow_count <= 10000)`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			return err
		}
	}
	return nil
}

func linkInbox(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE link_inbox (id INTEGER PRIMARY KEY, source_url TEXT NOT NULL UNIQUE, added_by TEXT NOT NULL, created_at INTEGER NOT NULL)`)
	return err
}

func giveawaySoftDeletes(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE giveaways ADD COLUMN deleted_at INTEGER`)
	return err
}

func taskEffort(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE giveaways ADD COLUMN task_effort TEXT NOT NULL DEFAULT ''
		CHECK(task_effort IN ('','basic','form','story','video'))`)
	return err
}

func users(ctx context.Context) error {
	return schema.Create(ctx, "users", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("email").Unique()
		t.String("password")
		t.RememberToken()
		t.Timestamps()
	})
}

func catalogue(ctx context.Context) error {
	for _, query := range []string{
		`CREATE TABLE categories (id INTEGER PRIMARY KEY, name TEXT NOT NULL, name_key TEXT NOT NULL UNIQUE)`,
		`CREATE TABLE labels (id INTEGER PRIMARY KEY, name TEXT NOT NULL, name_key TEXT NOT NULL UNIQUE)`,
		`CREATE TABLE giveaways (
			id INTEGER PRIMARY KEY, revision INTEGER NOT NULL DEFAULT 1,
			title TEXT NOT NULL, organizer TEXT NOT NULL, source_url TEXT NOT NULL UNIQUE,
			platform TEXT NOT NULL CHECK(platform IN ('instagram','tiktok','facebook','youtube','x','website','other')),
			status TEXT NOT NULL CHECK(status IN ('draft','upcoming','open','closed','announced','cancelled','archived')),
			category_id INTEGER REFERENCES categories(id),
			summary TEXT NOT NULL, prizes TEXT NOT NULL, prize_value TEXT NOT NULL,
			winner_count INTEGER CHECK(winner_count > 0), eligibility TEXT NOT NULL, region TEXT NOT NULL, entry_steps TEXT NOT NULL,
			starts_at TEXT NOT NULL, ends_at TEXT NOT NULL, announced_at TEXT NOT NULL, time_zone TEXT NOT NULL,
			deadline_unix INTEGER, rules_url TEXT NOT NULL, results_url TEXT NOT NULL, winner_details TEXT NOT NULL, notes TEXT NOT NULL,
			created_at DATETIME NOT NULL, updated_at DATETIME NOT NULL
		)`,
		`CREATE TABLE giveaway_labels (
			giveaway_id INTEGER NOT NULL REFERENCES giveaways(id) ON DELETE CASCADE,
			label_id INTEGER NOT NULL REFERENCES labels(id), PRIMARY KEY(giveaway_id, label_id)
		)`,
		`CREATE INDEX giveaways_status ON giveaways(status, deadline_unix)`,
		`CREATE INDEX giveaways_category ON giveaways(category_id)`,
		`CREATE INDEX giveaway_labels_label ON giveaway_labels(label_id, giveaway_id)`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			return err
		}
	}
	for _, name := range []string{"Cash & vouchers", "Electronics", "Fashion & beauty", "Food & drink", "Home & lifestyle", "Travel & experiences", "Other"} {
		if _, err := db.Exec(ctx, `INSERT INTO categories (name, name_key) VALUES (?, lower(?))`, name, name); err != nil {
			return err
		}
	}
	return nil
}
