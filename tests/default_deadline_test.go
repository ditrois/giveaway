package tests

import (
	"fmt"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/database/migrations"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

func TestTemporaryDeadlineSQLMatchesModelAndNeverSlides(t *testing.T) {
	c := newWorkspace(t)
	created := time.Date(2030, 1, 1, 12, 34, 56, 0, time.UTC)
	c.TravelTo(created)
	for i, spec := range []struct{ title, effort, announcement, end string }{
		{"Cap before announcement", "story", "2030-01-03T12:34", ""},
		{"Three days only", "basic", "", ""},
		{"Official deadline wins", "form", "2030-01-10T12:00", "2030-01-06T12:00"},
		{"Past announcement cutoff", "video", "2030-01-01T12:00", ""},
	} {
		g, labels, problems := actions.Validate(actions.Input{Title: spec.title, SourceURL: fmt.Sprintf("https://example.test/default/%d", i), Platform: "instagram", Status: "open", TimeZone: "UTC", TaskEffort: spec.effort, AnnouncedAt: spec.announcement, EndsAt: spec.end})
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		id, err := actions.Save(c.Context(), g, labels)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := actions.Find(c.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if !stored.CreatedAt.Equal(created) {
			t.Fatal("lost original creation time", stored.CreatedAt)
		}
		if i != 2 && stored.EndsAt != "" {
			t.Fatal("wrote estimated date into official field")
		}
	}
	for _, member := range []string{"jyo", "devi", "prema", "ersa"} {
		rows, err := actions.ActiveTasks(c.Context(), member)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 3 || rows[0].Title != "Cap before announcement" || rows[1].Title != "Three days only" || rows[2].Title != "Official deadline wins" {
			t.Fatal("incorrect ordering/visibility", member, rows)
		}
		for _, row := range rows {
			g, err := actions.Find(c.Context(), row.ID)
			if err != nil || row.Deadline() != g.Deadline() {
				t.Fatal("SQL/model display disagree", err)
			}
		}
	}
	login(t, c)
	c.Get("/tasks?effort=all").AssertOK().AssertSeeInOrder("Cap before announcement", "Three days only", "Official deadline wins").AssertSee("Tenggat sementara").AssertDontSee("Past announcement cutoff")
	c.Get("/?q=deadline&status=open").AssertOK().AssertSee("Official deadline wins")
	c.Get("/giveaways/1").AssertOK().AssertSee("2 Januari 2030 · 12:34").AssertSee("3 Januari 2030 · 12:34").AssertSee("Bukan deadline resmi")
	c.Get("/giveaways/1/edit").AssertOK().AssertSeeHTML(`name="ends_at" aria-describedby="deadline-hint" value=""`)
	before, err := actions.Find(c.Context(), 2)
	if err != nil {
		t.Fatal(err)
	}
	c.TravelTo(created.Add(time.Hour))
	before.Summary = "Edited without a new official deadline"
	if _, err := actions.Save(c.Context(), before, nil); err != nil {
		t.Fatal(err)
	}
	after, err := actions.Find(c.Context(), 2)
	if err != nil || !after.CreatedAt.Equal(created) || *after.TaskDeadlineUnix() != *before.TaskDeadlineUnix() {
		t.Fatal("editing reset cutoff", err)
	}
	if err := actions.SetTaskDone(c.Context(), "jyo", 2, 0, true); err != nil {
		t.Fatal(err)
	}
	c.TravelTo(created.Add(72*time.Hour - time.Second))
	rows, err := actions.ActiveTasks(c.Context(), "jyo")
	if err != nil || len(rows) != 2 {
		t.Fatal("disappeared early", rows, err)
	}
	c.TravelTo(created.Add(72 * time.Hour))
	rows, err = actions.ActiveTasks(c.Context(), "jyo")
	if err != nil || len(rows) != 1 || rows[0].Title != "Official deadline wins" {
		t.Fatal("wrong exact boundary", rows, err)
	}
	if err := actions.SetTaskDone(c.Context(), "jyo", 2, 0, false); err != actions.ErrInactiveGiveaway {
		t.Fatal("expired cutoff completion accepted", err)
	}
	n, err := db.SelectOne[int](c.Context(), `SELECT count(*) FROM giveaway_tasks WHERE giveaway_id=2 AND member='jyo' AND completed_at IS NOT NULL`)
	if err != nil || n != 1 {
		t.Fatal("lost completion", err)
	}
	// Passing a workspace cutoff is not proof that the actual giveaway ended.
	if eligible, err := actions.ResultEligible(c.Context(), 2); err != nil || eligible {
		t.Fatal("estimated date treated as official ending", err)
	}
}

func TestTemporaryDeadlineHonorsAccountExclusionsAndOfficialCorrection(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	id, err := actions.Save(c.Context(), models.Giveaway{Title: "Temporary Story", SourceURL: "https://example.test/story", Status: "open", Platform: "instagram", TaskEffort: "story", TimeZone: "Asia/Makassar"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.CreateSocialAccount(c.Context(), "jyo", "instagram", "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), `INSERT INTO account_task_exclusions(account_id,task_effort) VALUES(1,'story')`); err != nil {
		t.Fatal(err)
	}
	rows, err := actions.ActiveTasks(c.Context(), "jyo")
	if err != nil || len(rows) != 0 {
		t.Fatal("ignored exclusion", err)
	}
	login(t, c)
	f := url.Values{"title": {"Temporary Story"}, "source_url": {"https://example.test/story"}, "status": {"open"}, "platform": {"instagram"}, "task_effort": {"story"}, "time_zone": {"Asia/Makassar"}, "ends_at": {"2030-01-08T08:00"}, "revision": {"1"}}
	c.Post(fmt.Sprintf("/giveaways/%d", id), f).AssertRedirect(fmt.Sprintf("/giveaways/%d", id)).AssertDontSee("Tenggat sementara")
	g, err := actions.Find(c.Context(), id)
	if err != nil || g.TemporaryDeadline() || g.EndsAt != "2030-01-08T08:00" {
		t.Fatal("official correction not used", err)
	}
}

func TestDiscoveryActivationIsNarrowAndPreservesAllOtherData(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	for _, id := range []int64{668, 669, 670, 671, 672, 673, 768, 769} {
		g := models.Giveaway{Title: fmt.Sprintf("Import %d", id), SourceURL: fmt.Sprintf("https://www.instagram.com/p/Import%d/", id), Status: "draft", Platform: "instagram", TimeZone: "UTC", Summary: "Keep summary", EntrySteps: "Keep rules", Notes: "Keep conflict warning"}
		n, err := actions.Save(c.Context(), g, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(c.Context(), `UPDATE giveaways SET id=? WHERE id=?`, id, n); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		`UPDATE giveaways SET ends_at='2030-01-09T00:00',deadline_unix=1894147200 WHERE id=670`,
		`UPDATE giveaways SET deleted_at=123 WHERE id=671`,
		`UPDATE giveaways SET status='closed' WHERE id=672`,
		`UPDATE giveaways SET source_url='https://example.test/not-import' WHERE id=673`,
		`UPDATE giveaways SET announced_at='2030-01-02T00:00',announced_unix=1893542400 WHERE id=669`,
		`INSERT INTO giveaway_tasks(member,giveaway_id,completed_at) VALUES('jyo',669,12345)`,
		`INSERT INTO labels(name,name_key) VALUES('Preserved','preserved')`,
		`INSERT INTO giveaway_labels(giveaway_id,label_id) VALUES(669,1)`,
	} {
		if _, err := db.Exec(c.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	before, err := actions.Find(c.Context(), 669)
	if err != nil {
		t.Fatal(err)
	}
	var run func() error
	for _, m := range migrations.All {
		if m.Name == "0001_01_01_000015_activate_new_discovery" {
			run = func() error { return m.Run(c.Context()) }
		}
	}
	if run == nil {
		t.Fatal("migration missing")
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	after, err := actions.Find(c.Context(), 669)
	if err != nil {
		t.Fatal(err)
	}
	before.Status = "open"
	before.Revision++
	if !reflect.DeepEqual(before, after) {
		t.Fatal("activation changed unrelated data", before, after)
	}
	for _, id := range []int64{668, 670, 673, 769} {
		g, err := actions.Find(c.Context(), id)
		if err != nil || g.Status != "draft" {
			t.Fatal("activated out of scope", id, err)
		}
	}
	g, err := actions.Find(c.Context(), 768)
	if err != nil || g.Status != "open" {
		t.Fatal("upper range not activated", err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	g, err = actions.Find(c.Context(), 669)
	if err != nil || g.Revision != after.Revision {
		t.Fatal("activation not idempotent", err)
	}
	n, err := db.SelectOne[int](c.Context(), `SELECT count(*) FROM giveaway_tasks WHERE giveaway_id=669 AND completed_at=12345`)
	if err != nil || n != 1 {
		t.Fatal("completion changed", err)
	}
}
