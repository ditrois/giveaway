package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"go.laravel.com/db"
)

func TestOnlyJyoCanManageExistingGiveawayClassificationAndTrash(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	for _, path := range []string{"/giveaways/trash", "/giveaways/1/delete"} {
		c.Get(path).AssertRedirect("/login")
	}
	for _, action := range []string{"classify", "delete", "restore"} {
		c.Post("/giveaways/1/"+action, url.Values{"revision": {"1"}}).AssertStatus(http.StatusUnauthorized)
	}
	login(t, c)
	form := url.Values{"title": {"Protected program"}, "source_url": {"https://example.test/protected"}, "status": {"open"}, "platform": {"instagram"}, "task_effort": {"basic"}, "ends_at": {"2030-02-01T12:00"}, "time_zone": {"UTC"}, "category": {"1"}}
	c.Post("/giveaways", form).AssertRedirect("/giveaways/1")
	c.Get("/tasks").AssertOK().AssertSee("Kelola program").AssertSeeHTML(`action="/giveaways/1/classify?effort=basic"`).AssertSee("Hapus program").AssertSee("Sampah program")
	c.WithHeader("Sec-Fetch-Site", "cross-site").Post("/giveaways/1/delete", url.Values{"revision": {"1"}}).AssertStatus(419)
	c.Post("/logout", nil).AssertRedirect("/login")
	for _, member := range []struct{ id, name string }{{"devi", "Devi"}, {"prema", "Prema"}, {"ersa", "Ersa"}} {
		loginAs(t, c, member.id, member.name)
		c.Get("/tasks").AssertOK().AssertSee("Protected program").AssertDontSee("Kelola program").AssertDontSee("Sampah program").AssertDontSee("Hapus program")
		c.Get("/giveaways/1").AssertOK().AssertDontSee("Hapus program")
		c.Get("/giveaways/1/edit").AssertOK().AssertSeeHTML(`<select name="category" disabled>`).AssertSeeHTML(`<select name="task_effort" aria-describedby="effort-hint" disabled>`)
		c.Get("/giveaways/trash").AssertStatus(http.StatusForbidden)
		c.Get("/giveaways/1/delete").AssertStatus(http.StatusForbidden)
		for _, action := range []string{"classify", "delete", "restore"} {
			c.Post("/giveaways/1/"+action, url.Values{"revision": {"1"}, "task_effort": {"story"}, "category": {"2"}}).AssertStatus(http.StatusForbidden)
		}
		form.Set("revision", "1")
		form.Set("task_effort", "story")
		c.Post("/giveaways/1", form).AssertStatus(http.StatusForbidden)
		form.Set("task_effort", "basic")
		form.Set("category", "2")
		c.Post("/giveaways/1", form).AssertStatus(http.StatusForbidden)
		form.Set("category", "1")
		c.Post("/logout", nil).AssertRedirect("/login")
	}
	loginAs(t, c, "devi", "Devi")
	form.Set("notes", "Metadata editing remains available")
	c.Post("/giveaways/1", form).AssertRedirect("/giveaways/1").AssertSee("Metadata editing remains available")
	g, err := actions.Find(c.Context(), 1)
	if err != nil || g.TaskEffort != "basic" || g.CategoryID == nil || *g.CategoryID != 1 || g.Revision != 2 {
		t.Fatalf("unexpected giveaway after denied changes: %v, %v", g, err)
	}
}

func TestJyoMoveDeleteAndRestorePreserveProgramAndCompletionHistory(t *testing.T) {
	c := newWorkspace(t)
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	c.TravelTo(now)
	login(t, c)
	c.Post("/taxonomy/labels", url.Values{"name": {"Verified rules"}}).AssertRedirect("/taxonomy")
	label, err := db.SelectOne[int64](c.Context(), "SELECT id FROM labels WHERE name='Verified rules'")
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"title": {"Preserved program"}, "source_url": {"https://example.test/preserved"}, "organizer": {"Organizer"}, "status": {"open"}, "platform": {"instagram"}, "task_effort": {"basic"}, "ends_at": {"2030-02-01T12:00"}, "time_zone": {"UTC"}, "category": {"1"}, "labels[]": {fmt.Sprint(label)}, "notes": {"Original notes"}, "entry_steps": {"Follow the original instructions"}, "prizes": {"Original prize"}}
	c.Post("/giveaways", form).AssertRedirect("/giveaways/1")
	before, err := actions.Find(c.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Post("/tasks/1", url.Values{"state": {"done"}}).AssertRedirect("/tasks?effort=basic")
	c.Post("/settings/accounts", url.Values{"platform": {"instagram"}, "handle": {"jyo_test"}}).AssertRedirect("/settings/accounts")
	account, err := db.SelectOne[int64](c.Context(), "SELECT id FROM social_accounts WHERE member='jyo'")
	if err != nil {
		t.Fatal(err)
	}
	c.Post("/tasks/1", url.Values{"state": {"done"}, "account_id": {fmt.Sprint(account)}}).AssertRedirect("/tasks?effort=basic")
	c.Post(fmt.Sprintf("/settings/accounts/%d", account), url.Values{"action": {"exclusions"}, "excluded_efforts[]": {"video"}}).AssertRedirect("/settings/accounts")
	type progress struct{ CompletedAt int64 }
	history, err := db.SelectOne[progress](c.Context(), "SELECT completed_at FROM giveaway_account_tasks WHERE giveaway_id=1")
	if err != nil {
		t.Fatal(err)
	}
	c.Post("/giveaways/1/classify?effort=basic", url.Values{"revision": {"1"}, "task_effort": {"video"}, "category": {"2"}}).AssertRedirect("/tasks?effort=basic").AssertDontSee("Preserved program")
	c.Get("/tasks?effort=video").AssertOK().AssertDontSee("Preserved program") // Existing account exclusion applies to the new group.
	c.Post("/giveaways/1/classify?effort=video", url.Values{"revision": {"2"}, "task_effort": {"story"}, "category": {"2"}}).AssertRedirect("/tasks?effort=video")
	c.Get("/tasks?effort=story").AssertOK().AssertSee("Preserved program").AssertSee("1 dari 1 akun selesai")
	c.Get("/giveaways/1/delete?effort=story").AssertOK().AssertSee("Hapus program?").AssertSee("seluruh tim").AssertSeeHTML(`action="/giveaways/1/delete?effort=story"`)
	c.Get("/giveaways/1").AssertOK() // Confirmation GET did not remove it.
	c.Post("/giveaways/1/delete?effort=story", url.Values{"revision": {"3"}}).AssertRedirect("/tasks?effort=story").AssertDontSee("Preserved program")
	for _, path := range []string{"/", "/?status=open&q=Preserved", "/tasks?effort=all"} {
		c.Get(path).AssertOK().AssertDontSee("Preserved program")
	}
	for _, path := range []string{"/giveaways/1", "/giveaways/1/edit", "/giveaways/1/delete"} {
		c.Get(path).AssertNotFound()
	}
	c.Post("/tasks/1", url.Values{"state": {"pending"}, "account_id": {fmt.Sprint(account)}}).AssertStatus(http.StatusConflict)
	form.Set("revision", "4")
	c.Post("/giveaways/1", form).AssertStatus(http.StatusConflict)
	c.Post("/giveaways", form).AssertUnprocessable().AssertSee("sudah digunakan pada program lain")
	c.Get("/giveaways/trash").AssertOK().AssertSee("Preserved program").AssertSee("1 Januari 2030 · 00:00 UTC")
	// Expiry while in trash must never be extended by restoration.
	c.TravelTo(time.Date(2030, 3, 1, 0, 0, 0, 0, time.UTC))
	// Giveaway expiry does not expire the member's one-year login.
	c.Post("/giveaways/1/restore", url.Values{"revision": {"4"}}).AssertRedirect("/giveaways/trash").AssertDontSee("Preserved program")
	c.Get("/tasks?effort=all").AssertOK().AssertDontSee("Preserved program")
	c.Get("/?status=open").AssertOK().AssertSee("Preserved program")
	after, err := actions.Find(c.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	before.TaskEffort = "story"
	category := int64(2)
	before.CategoryID = &category
	before.Category = after.Category
	before.Revision = after.Revision
	before.UpdatedAt = after.UpdatedAt
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("program metadata/history links changed unexpectedly:\nbefore: %#v\nafter: %#v", before, after)
	}
	preserved, err := db.SelectOne[progress](c.Context(), "SELECT completed_at FROM giveaway_account_tasks WHERE giveaway_id=1")
	if err != nil || preserved != history {
		t.Fatalf("account history changed: %v %v", preserved, err)
	}
	memberDone, err := db.SelectOne[int64](c.Context(), "SELECT completed_at FROM giveaway_tasks WHERE giveaway_id=1 AND member='jyo'")
	if err != nil || memberDone != now.Unix() {
		t.Fatalf("member history changed: %d %v", memberDone, err)
	}
	excluded, err := db.SelectOne[int64](c.Context(), "SELECT count(*) FROM account_task_exclusions WHERE account_id=? AND task_effort='video'", account)
	if err != nil || excluded != 1 {
		t.Fatalf("exclusions changed: %d %v", excluded, err)
	}
}

func TestJyoManagementRejectsStaleAndInvalidChanges(t *testing.T) {
	c := newWorkspace(t)
	login(t, c)
	c.Post("/giveaways", url.Values{"title": {"Concurrency program"}, "source_url": {"https://example.test/concurrency"}, "platform": {"instagram"}, "status": {"draft"}, "task_effort": {"basic"}}).AssertRedirect("/giveaways/1")
	for _, values := range []url.Values{
		{"revision": {"0"}, "task_effort": {"story"}}, {"revision": {"1"}, "task_effort": {"bad"}}, {"revision": {"1"}, "task_effort": {"story"}, "category": {"-1"}},
	} {
		c.Post("/giveaways/1/classify", values).AssertStatus(http.StatusBadRequest)
	}
	c.Post("/giveaways/1/classify", url.Values{"revision": {"1"}, "task_effort": {"story"}, "category": {"999999"}}).AssertUnprocessable()
	c.Post("/giveaways/1/classify?effort=https://bad.test", url.Values{"revision": {"1"}, "task_effort": {"story"}}).AssertRedirect("/tasks?effort=basic")
	c.Post("/giveaways/1/classify", url.Values{"revision": {"1"}, "task_effort": {"video"}}).AssertStatus(http.StatusConflict)
	c.Post("/giveaways/1/delete", url.Values{"revision": {"1"}}).AssertStatus(http.StatusConflict)
	c.Post("/giveaways/1/restore", url.Values{"revision": {"2"}}).AssertStatus(http.StatusConflict)
	c.Post("/giveaways/1/delete", url.Values{"revision": {"2"}}).AssertRedirect("/tasks?effort=basic")
	c.Post("/giveaways/1/delete", url.Values{"revision": {"3"}}).AssertStatus(http.StatusConflict)
	c.Post("/giveaways/1/classify", url.Values{"revision": {"3"}, "task_effort": {"video"}}).AssertStatus(http.StatusConflict)
	c.Post("/giveaways/1/restore", url.Values{"revision": {"2"}}).AssertStatus(http.StatusConflict)
	c.Post("/giveaways/1/restore", url.Values{"revision": {"3"}}).AssertRedirect("/giveaways/trash")
	c.Get("/giveaways/1").AssertOK().AssertSee("Perlu unggah Story")
	c.Post("/giveaways/1/restore", url.Values{"revision": {"4"}}).AssertStatus(http.StatusConflict)
}
