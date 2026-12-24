package tests

import (
	"net/url"
	"testing"
	"time"
)

func TestTaskRegionTabsCombineWithEffortAndPreserveSelection(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 2, 1, 0, 0, 0, 0, time.UTC))
	login(t, c)
	for _, f := range []struct{ title, region, effort string }{
		{"Lokal ringkas", "Indonesia", "basic"}, {"Global ringkas", "Worldwide", "basic"},
		{"Belum jelas", "", "basic"}, {"Lokal cerita", "Bali", "story"},
	} {
		c.Post("/giveaways", url.Values{"title": {f.title}, "source_url": {"https://example.test/" + url.PathEscape(f.title)},
			"platform": {"instagram"}, "status": {"open"}, "task_effort": {f.effort}, "region": {f.region},
			"ends_at": {"2030-02-09T12:00"}, "time_zone": {"UTC"}}).AssertSee(f.title)
	}
	c.Get("/tasks?effort=basic&region=indonesia").AssertOK().
		AssertSeeHTML(`href="/tasks?effort=basic&amp;region=indonesia" aria-current="page"`).
		AssertSeeHTML(`action="/tasks/1?effort=basic&amp;region=indonesia"`).
		AssertSee("Lokal ringkas").AssertDontSee("Global ringkas").AssertDontSee("Belum jelas").AssertDontSee("Lokal cerita")
	c.Get("/tasks?effort=basic&region=international").AssertOK().AssertSee("Global ringkas").AssertDontSee("Lokal ringkas")
	c.Get("/tasks?effort=basic&region=unknown").AssertOK().AssertSee("Belum jelas").AssertDontSee("Global ringkas")
	c.Get("/tasks?effort=all&region=indonesia").AssertOK().AssertSee("Lokal ringkas").AssertSee("Lokal cerita").AssertDontSee("Global ringkas")
	c.Post("/tasks/1?effort=basic&region=indonesia", url.Values{"state": {"done"}}).
		AssertRedirect("/tasks?effort=basic&region=indonesia").AssertSee("Batalkan selesai")
	c.Post("/giveaways/1/classify?effort=basic&region=indonesia", url.Values{"revision": {"1"}, "task_effort": {"story"}}).
		AssertRedirect("/tasks?effort=basic&region=indonesia")
}
