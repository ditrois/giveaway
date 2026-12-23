package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

func TestTaskExclusionsArePerAccountAndDoNotEraseCompletion(t *testing.T) {
	c := newWorkspace(t)
	now := time.Date(2030, 4, 10, 8, 0, 0, 0, time.UTC)
	c.TravelTo(now)
	loginAs(t, c, "ersa", "Ersa")
	for _, handle := range []string{"ersa_utama", "ersa_kedua"} {
		c.Post("/settings/accounts", url.Values{"platform": {"instagram"}, "handle": {handle}}).
			AssertRedirect("/settings/accounts")
	}
	first, err := db.SelectOne[int64](c.Context(), "SELECT id FROM social_accounts WHERE handle='ersa_utama'")
	if err != nil {
		t.Fatal(err)
	}
	firstPath := fmt.Sprintf("/settings/accounts/%d", first)
	second, err := db.SelectOne[int64](c.Context(), "SELECT id FROM social_accounts WHERE handle='ersa_kedua'")
	if err != nil {
		t.Fatal(err)
	}
	secondPath := fmt.Sprintf("/settings/accounts/%d", second)

	deadline := now.Add(time.Hour).Unix()
	for _, spec := range []struct{ effort, title string }{
		{"basic", "Program sederhana"}, {"story", "Program cerita"}, {"video", "Program video"}, {"", "Program belum dinilai"},
	} {
		if _, err := actions.Save(c.Context(), models.Giveaway{Title: spec.title, SourceURL: "https://example.test/" + spec.effort,
			Platform: "instagram", Status: "open", TaskEffort: spec.effort, DeadlineUnix: &deadline}, nil); err != nil {
			t.Fatal(err)
		}
	}
	firstDone := url.Values{"state": {"done"}, "account_id": {fmt.Sprint(first)}}
	c.Post("/tasks/1", firstDone).AssertRedirect("/tasks?effort=basic").AssertSee("1 dari 2 akun selesai")

	c.Post(firstPath, url.Values{"action": {"exclusions"}, "excluded_efforts[]": {"basic", "story", "ungrouped"}}).
		AssertRedirect("/settings/accounts").AssertSeeHTML(`value="basic" checked`).AssertSeeHTML(`value="story" checked`).
		AssertSeeHTML(`value="ungrouped" checked`)
	c.Post(firstPath, url.Values{"action": {"exclusions"}, "excluded_efforts[]": {"bukan-jenis"}}).
		AssertUnprocessable().AssertSee("Pilih jenis tugas yang tersedia")
	for _, filter := range []string{"basic", "story", "ungrouped"} {
		c.Get("/tasks?effort=" + filter).AssertOK().AssertSee("@ersa_kedua").AssertDontSee("@ersa_utama").AssertSee("0 dari 1 akun selesai")
	}
	c.Get("/tasks?effort=video").AssertOK().AssertSee("@ersa_utama").AssertSee("@ersa_kedua")
	c.Post("/tasks/1", firstDone).AssertStatus(http.StatusConflict)
	c.Post(secondPath, url.Values{"action": {"exclusions"}, "excluded_efforts[]": {"basic"}}).AssertRedirect("/settings/accounts")
	c.Get("/tasks").AssertOK().AssertSee("Follow, like & komen (0)").AssertDontSee("Program sederhana")
	c.Post("/tasks/1", url.Values{"state": {"done"}}).AssertStatus(http.StatusConflict)

	c.Post(firstPath, url.Values{"action": {"exclusions"}}).AssertRedirect("/settings/accounts").AssertDontSeeHTML(`value="story" checked`)
	c.Get("/tasks").AssertOK().AssertSee("1 dari 1 akun selesai").AssertSee("Batalkan selesai untuk akun IG @ersa_utama").
		AssertDontSee("@ersa_kedua")
	c.Post("/logout", nil).AssertRedirect("/login")
	loginAs(t, c, "jyo", "Jyo")
	c.Post(secondPath, url.Values{"action": {"exclusions"}, "excluded_efforts[]": {"video"}}).AssertNotFound()
	c.Get("/tasks").AssertOK().AssertSee("Follow, like & komen (1)").AssertSee("Program sederhana").AssertDontSee("@ersa_utama")
}
