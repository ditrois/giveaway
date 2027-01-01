package tests

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/database/migrations"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

const refreshRequestUnix int64 = 1798816679 // 2027-01-01 15:17:59 UTC

func runRequestedRefresh(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, m := range migrations.All {
		if m.Name == "0001_01_01_000016_refresh_five_temporary_windows" {
			if err := m.Run(ctx); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("refresh migration missing")
}

func TestFiveRequestedRefreshesPreserveDataAndSurviveOrdinaryEdits(t *testing.T) {
	c := newWorkspace(t)
	created := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	c.TravelTo(created)
	targets := []struct {
		id     int64
		source string
	}{
		{11, "https://www.instagram.com/p/DhLAB9HGH-m/"},
		{66, "https://www.instagram.com/p/Dg7MsQkHHTE/"},
		{75, "https://www.instagram.com/p/DgpH2I0mJo8/"},
		{90, "https://www.instagram.com/p/DhJ-mWZpvPJ/"},
		{94, "https://www.instagram.com/p/Dg9l4dwlImi/"},
	}
	for _, spec := range targets {
		id, err := actions.Save(c.Context(), models.Giveaway{Title: fmt.Sprintf("Refresh %d", spec.id), SourceURL: spec.source, Status: "open", Platform: "instagram", TaskEffort: "story", TimeZone: "Asia/Jakarta", Notes: "Keep evidence", Eligibility: "Keep qualifications", WinnerDetails: "Keep old winner evidence"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(c.Context(), `UPDATE giveaways SET id=? WHERE id=?`, spec.id, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := actions.CreateSocialAccount(c.Context(), "jyo", "instagram", "isa_saya_isa"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO giveaway_tasks(member,giveaway_id,completed_at) VALUES('jyo',11,12345)`,
		`INSERT INTO giveaway_account_tasks(account_id,giveaway_id,completed_at) VALUES(1,11,12345)`,
		`INSERT INTO account_task_exclusions(account_id,task_effort) VALUES(1,'video')`,
		`INSERT INTO labels(name,name_key) VALUES('Preserved','preserved')`,
		`INSERT INTO giveaway_labels(giveaway_id,label_id) VALUES(94,1)`,
		`INSERT INTO giveaway_results(giveaway_id,state,team_outcome,notes,checked_by,checked_at) VALUES(94,'recorded','won','Keep result','jyo',12345)`,
	} {
		if _, err := db.Exec(c.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	before, err := actions.Find(c.Context(), 94)
	if err != nil {
		t.Fatal(err)
	}
	c.TravelTo(time.Unix(refreshRequestUnix, 0))
	if rows, err := actions.ActiveTasks(c.Context(), "jyo"); err != nil || len(rows) != 0 {
		t.Fatal("old windows should have expired", err)
	}
	runRequestedRefresh(t, c.Context())
	after, err := actions.Find(c.Context(), 94)
	if err != nil {
		t.Fatal(err)
	}
	base := refreshRequestUnix
	before.TemporaryDeadlineBaseUnix = &base
	before.Revision++
	if !reflect.DeepEqual(before, after) {
		t.Fatal("refresh changed unrelated data", before, after)
	}
	for _, member := range []string{"jyo", "devi", "prema", "ersa"} {
		rows, err := actions.ActiveTasks(c.Context(), member)
		if err != nil || len(rows) != 5 {
			t.Fatal("not all five visible", member, len(rows), err)
		}
		for i, row := range rows {
			g, err := actions.Find(c.Context(), row.ID)
			if err != nil || row.ID != targets[i].id || row.Deadline() != g.Deadline() || row.DeadlineNotice() != g.DeadlineNotice() || *g.TaskDeadlineUnix() != base+72*60*60 || g.EndsAt != "" || !g.CreatedAt.Equal(created) {
				t.Fatal("SQL/model cutoff mismatch", row.ID, err)
			}
		}
		if member == "jyo" && !rows[0].Done() {
			t.Fatal("lost previous completion")
		}
	}
	login(t, c)
	c.Get("/tasks?effort=all").AssertOK().AssertSee("Refresh 94").AssertSee("diperbarui atas permintaan pemilik").AssertSee("4 Januari 2027 · 22:17")
	c.Get("/giveaways/94").AssertOK().AssertSee("1 Januari 2027 · 22:17").AssertSee("Bukan deadline resmi")
	c.Get("/giveaways/94/edit").AssertOK().AssertSeeHTML(`name="ends_at" aria-describedby="deadline-hint" value=""`)
	list, _, err := actions.List(c.Context(), actions.Filters{Q: "Refresh", Status: "open", Page: 1})
	if err != nil || len(list) != 5 || list[0].Deadline() != after.Deadline() {
		t.Fatal("catalogue cutoff mismatch", err)
	}
	// Reapplying, restarting or editing must never advance the fixed base.
	c.TravelTo(time.Unix(base+3600, 0))
	runRequestedRefresh(t, c.Context())
	again, err := actions.Find(c.Context(), 94)
	if err != nil || !reflect.DeepEqual(after, again) {
		t.Fatal("migration replay reset data", err)
	}
	again.Summary = "Ordinary catalogue edit"
	again.TemporaryDeadlineBaseUnix = nil // normal form input has no override field
	if _, err := actions.Save(c.Context(), again, []int64{1}); err != nil {
		t.Fatal(err)
	}
	again, err = actions.Find(c.Context(), 94)
	if err != nil || again.TemporaryDeadlineBaseUnix == nil || *again.TemporaryDeadlineBaseUnix != base || !again.CreatedAt.Equal(created) {
		t.Fatal("normal edit cleared or reset refresh", err)
	}
	for _, q := range []string{
		`SELECT count(*) FROM giveaway_account_tasks WHERE account_id=1 AND giveaway_id=11 AND completed_at=12345`,
		`SELECT count(*) FROM giveaway_tasks WHERE member='jyo' AND giveaway_id=11 AND completed_at=12345`,
		`SELECT count(*) FROM account_task_exclusions WHERE account_id=1 AND task_effort='video'`,
		`SELECT count(*) FROM giveaway_labels WHERE giveaway_id=94 AND label_id=1`,
		`SELECT count(*) FROM giveaway_results WHERE giveaway_id=94 AND state='recorded' AND team_outcome='won' AND notes='Keep result' AND checked_at=12345`,
	} {
		n, err := db.SelectOne[int](c.Context(), q)
		if err != nil || n != 1 {
			t.Fatal("history/settings changed", q, err)
		}
	}
	c.TravelTo(time.Unix(base+72*60*60-1, 0))
	if rows, err := actions.ActiveTasks(c.Context(), "jyo"); err != nil || len(rows) != 5 {
		t.Fatal("refresh expired too early", err)
	}
	c.TravelTo(time.Unix(base+72*60*60, 0))
	if rows, err := actions.ActiveTasks(c.Context(), "jyo"); err != nil || len(rows) != 0 {
		t.Fatal("refresh did not expire at fixed boundary", err)
	}
}

func TestRefreshMigrationSkipsUnrelatedOrProtectedRecords(t *testing.T) {
	for _, spec := range []struct{ name, query string }{
		{"different id", `UPDATE giveaways SET id=95 WHERE id=94`},
		{"different source", `UPDATE giveaways SET source_url='https://www.instagram.com/p/OtherSource/' WHERE id=94`},
		{"other platform", `UPDATE giveaways SET platform='tiktok' WHERE id=94`},
		{"closed", `UPDATE giveaways SET status='closed' WHERE id=94`},
		{"draft", `UPDATE giveaways SET status='draft' WHERE id=94`},
		{"archived", `UPDATE giveaways SET status='archived' WHERE id=94`},
		{"trash", `UPDATE giveaways SET deleted_at=12345 WHERE id=94`},
		{"official text", `UPDATE giveaways SET ends_at='2027-01-20T00:00' WHERE id=94`},
		{"official unix", `UPDATE giveaways SET deadline_unix=1800403200 WHERE id=94`},
		{"prior refresh", `UPDATE giveaways SET temporary_deadline_base_unix=12345 WHERE id=94`},
	} {
		t.Run(spec.name, func(t *testing.T) {
			c := newWorkspace(t)
			id, err := actions.Save(c.Context(), models.Giveaway{Title: "Guarded", SourceURL: "https://www.instagram.com/p/Dg9l4dwlImi/", Status: "open", Platform: "instagram", TimeZone: "UTC"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(c.Context(), `UPDATE giveaways SET id=94 WHERE id=?`, id); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(c.Context(), spec.query); err != nil {
				t.Fatal(err)
			}
			before, err := db.SelectOne[models.Giveaway](c.Context(), `SELECT * FROM giveaways`)
			if err != nil {
				t.Fatal(err)
			}
			runRequestedRefresh(t, c.Context())
			after, err := db.SelectOne[models.Giveaway](c.Context(), `SELECT * FROM giveaways`)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("refreshed protected record", err)
			}
		})
	}
}

func TestRefreshedSQLStillCapsAnnouncementsAndHonorsOfficialDeadline(t *testing.T) {
	c := newWorkspace(t)
	base := time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)
	c.TravelTo(base.Add(-30 * 24 * time.Hour))
	for i, spec := range []struct{ name, announcement, end string }{
		{"Capped refresh", "2030-01-12T12:00", ""},
		{"Three day refresh", "", ""},
		{"Official date", "2030-01-20T12:00", "2030-01-18T12:00"},
		{"Past announcement", "2030-01-10T12:00", ""},
	} {
		g, labels, problems := actions.Validate(actions.Input{Title: spec.name, SourceURL: fmt.Sprintf("https://example.test/refreshed/%d", i), Status: "open", Platform: "instagram", TimeZone: "UTC", AnnouncedAt: spec.announcement, EndsAt: spec.end})
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		id, err := actions.Save(c.Context(), g, labels)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(c.Context(), `UPDATE giveaways SET temporary_deadline_base_unix=? WHERE id=?`, base.Unix(), id); err != nil {
			t.Fatal(err)
		}
	}
	c.TravelTo(base)
	rows, err := actions.ActiveTasks(c.Context(), "jyo")
	if err != nil || len(rows) != 3 || rows[0].Title != "Capped refresh" || rows[1].Title != "Three day refresh" || rows[2].Title != "Official date" {
		t.Fatal("wrong refresh ordering/visibility", err, rows)
	}
	for _, row := range rows {
		g, err := actions.Find(c.Context(), row.ID)
		if err != nil || row.Deadline() != g.Deadline() || row.DeadlineNotice() != g.DeadlineNotice() {
			t.Fatal("task/model mismatch", err)
		}
	}
	c.TravelTo(base.Add(24 * time.Hour))
	rows, err = actions.ActiveTasks(c.Context(), "jyo")
	if err != nil || len(rows) != 2 || rows[0].Title != "Three day refresh" {
		t.Fatal("announcement-minus-one-day not enforced", err)
	}
	c.TravelTo(base.Add(72 * time.Hour))
	rows, err = actions.ActiveTasks(c.Context(), "jyo")
	if err != nil || len(rows) != 1 || rows[0].Title != "Official date" || rows[0].DeadlineNotice() != "" {
		t.Fatal("official deadline overwritten or refresh slid", err)
	}
}
