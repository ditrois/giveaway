package tests

import (
	"net/url"
	"testing"
	"time"
)

func TestEntryStepsLinksRenderOnTasksAndDetails(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 2, 1, 0, 0, 0, 0, time.UTC))
	login(t, c)
	c.Post("/giveaways", url.Values{"title": {"Uji tautan"}, "source_url": {"https://example.test/ig"},
		"platform": {"instagram"}, "status": {"open"}, "task_effort": {"basic"}, "ends_at": {"2030-02-09T12:00"}, "time_zone": {"UTC"},
		"entry_steps": {"Ikuti @contoh.id.\nJangan tampilkan <b>HTML</b> atau tautkan info@contoh.id."}}).
		AssertRedirect("/giveaways/1")
	for _, path := range []string{"/tasks", "/giveaways/1"} {
		c.Get(path).AssertOK().
			AssertSeeHTML(`<a href="https://www.instagram.com/contoh.id" target="_blank" rel="noopener noreferrer">@contoh.id</a>.`).
			AssertSeeHTML(`&lt;b&gt;HTML&lt;/b&gt;`).AssertDontSeeHTML(`<b>HTML</b>`).AssertSee("info@contoh.id")
	}
}
