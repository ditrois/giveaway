package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"go.laravel.com/db"
)

func TestSharedLoginOnlyAllowsListedMembers(t *testing.T) {
	c := newWorkspace(t)
	page := c.Get("/login").AssertOK().AssertSeeInOrder("Jyo", "Devi", "Prema", "Ersa").AssertDontSeeHTML(`<select name="member"`)
	for _, member := range []string{"jyo", "devi", "prema", "ersa"} {
		page.AssertSeeHTML(`type="radio" name="member" value="` + member + `" required`)
	}
	c.Post("/login", url.Values{"member": {"owner"}, "password": {testPassword}}).AssertUnprocessable()
	c.Post("/login", url.Values{"member": {"prema"}, "password": {"incorrect"}}).AssertUnprocessable().AssertDontSee("incorrect").
		AssertSeeHTML(`type="radio" name="member" value="prema" required checked`)
	c.Get("/tasks").AssertRedirect("/login")
	loginAs(t, c, "prema", "Prema")
	c.Get("/tasks").AssertSeeHTML(`<span class="member-name">Prema</span>`)
	c.Post("/logout", nil).AssertRedirect("/login")
	loginAs(t, c, "ersa", "Ersa")
}

func TestPersonalTasksOnlyShowOpenGiveawaysWithinTime(t *testing.T) {
	c := newWorkspace(t)
	now := time.Date(2030, 4, 10, 8, 0, 0, 0, time.UTC)
	c.TravelTo(now)
	login(t, c)
	type example struct{ title, status, start, end string }
	var soon, later int64
	for i, item := range []example{
		{"Available later today", "open", "2030-04-10T15:59", "2030-04-10T20:00"},
		{"Available soonest", "open", "2030-04-10T16:00", "2030-04-10T17:00"},
		{"Not started yet", "open", "2030-04-10T16:01", "2030-04-10T21:00"},
		{"At cutoff", "open", "", "2030-04-10T16:00"},
		{"Already expired", "open", "", "2030-04-10T15:59"},
		{"Missing deadline", "open", "", ""},
		{"Unverified draft", "draft", "", "2030-04-11T12:00"},
		{"Upcoming entry", "upcoming", "", "2030-04-11T12:00"},
		{"Closed entry", "closed", "", "2030-04-11T12:00"},
		{"Archived entry", "archived", "", "2030-04-11T12:00"},
	} {
		g, _, problems := actions.Validate(actions.Input{Title: item.title, SourceURL: fmt.Sprintf("https://example.test/giveaway/%d", i),
			Platform: "website", Status: item.status, StartsAt: item.start, EndsAt: item.end, TimeZone: "Asia/Makassar", EntrySteps: "Enter on the original post."})
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		id, err := actions.Save(c.Context(), g, nil)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			later = id
		}
		if i == 1 {
			soon = id
		}
	}
	res := c.Get("/tasks?effort=all").AssertOK().AssertSeeInOrder("Available soonest", "Available later today", "Missing deadline").AssertSee("17:00").AssertSee("Buka sumber").AssertSee("Cara ikut").AssertSee("sementara")
	for _, title := range []string{"Not started yet", "At cutoff", "Already expired", "Unverified draft", "Upcoming entry", "Closed entry", "Archived entry"} {
		res.AssertDontSee(title)
	}
	soonPath := fmt.Sprintf("/tasks/%d?effort=all", soon)
	c.Post(soonPath, url.Values{"state": {"invalid"}}).AssertBadRequest()
	c.Post(soonPath, url.Values{"state": {"done"}, "member": {"devi"}}).AssertRedirect("/tasks?effort=all").AssertSee("Batalkan selesai")
	c.Post(soonPath, url.Values{"state": {"done"}}).AssertRedirect("/tasks?effort=all").AssertSee("Batalkan selesai")
	count, err := db.SelectOne[int](c.Context(), `SELECT count(*) FROM giveaway_tasks WHERE giveaway_id=? AND member='jyo' AND completed_at IS NOT NULL`, soon)
	if err != nil || count != 1 {
		t.Fatalf("Jyo's task not marked done exactly once: count=%d, err=%v", count, err)
	}
	c.Post("/logout", nil).AssertRedirect("/login")
	loginAs(t, c, "devi", "Devi")
	c.Get("/tasks?effort=all").AssertSee("Available soonest").AssertDontSee("Batalkan selesai")
	c.Post(fmt.Sprintf("/tasks/%d?effort=all", later), url.Values{"state": {"done"}}).AssertRedirect("/tasks?effort=all").AssertSee("Batalkan selesai")
	c.Post("/logout", nil).AssertRedirect("/login")
	loginAs(t, c, "jyo", "Jyo")
	c.Get("/tasks?effort=all").AssertSeeInOrder("Available later today", "Available soonest").AssertSee("Batalkan selesai")
	c.Post(soonPath, url.Values{"state": {"pending"}}).AssertRedirect("/tasks?effort=all").AssertDontSee("Batalkan selesai")
	c.Post(soonPath, url.Values{"state": {"done"}}).AssertRedirect("/tasks?effort=all").AssertSee("Batalkan selesai")
	c.TravelTo(now.Add(time.Hour))
	c.Get("/tasks?effort=all").AssertSee("Not started yet").AssertDontSee("Available soonest")
	c.Post(soonPath, url.Values{"state": {"pending"}}).AssertStatus(http.StatusConflict).AssertSee("sudah tidak ada di daftar tugas aktif")
	count, err = db.SelectOne[int](c.Context(), `SELECT count(*) FROM giveaway_tasks WHERE giveaway_id=? AND member='jyo' AND completed_at IS NOT NULL`, soon)
	if err != nil || count != 1 {
		t.Fatalf("expired completion should be retained: count=%d, err=%v", count, err)
	}
}
