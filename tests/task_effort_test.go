package tests

import (
	"net/url"
	"testing"
	"time"
)

func TestTasksGroupedByEffortWithEarliestDeadlineFirstWithinGroup(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 2, 1, 0, 0, 0, 0, time.UTC))
	login(t, c)
	for _, fixture := range []struct{ title, effort, deadline string }{
		{"Tugas video", "video", "2030-02-03T12:00"},
		{"Tugas interaksi akhir", "basic", "2030-02-10T12:00"},
		{"Tugas Story", "story", "2030-02-02T12:00"},
		{"Tugas formulir", "form", "2030-02-08T12:00"},
		{"Tugas interaksi awal", "basic", "2030-02-06T12:00"},
		{"Tugas perlu ditinjau", "", "2030-02-09T12:00"},
	} {
		c.Post("/giveaways", url.Values{"title": {fixture.title}, "source_url": {"https://example.test/" + url.PathEscape(fixture.title)},
			"platform": {"instagram"}, "status": {"open"}, "task_effort": {fixture.effort}, "ends_at": {fixture.deadline}, "time_zone": {"UTC"}}).AssertSee(fixture.title)
	}
	c.Get("/tasks?effort=all").AssertOK().AssertSeeInOrder("Follow, like & komen", "Tugas interaksi awal", "Tugas interaksi akhir",
		"Perlu isi formulir", "Tugas formulir", "Perlu unggah Story", "Tugas Story", "Perlu buat video", "Tugas video", "Belum dikelompokkan", "Tugas perlu ditinjau")
	c.Post("/tasks/1?effort=all", url.Values{"state": {"done"}}).AssertRedirect("/tasks?effort=all").AssertSeeInOrder("Tugas perlu ditinjau", "Perlu buat video", "Tugas video")
	c.Get("/giveaways/1/edit").AssertOK().AssertSeeHTML(`<option value="video" selected`)
	form := url.Values{"title": {"Tugas video"}, "source_url": {"https://example.test/video"}, "platform": {"instagram"}, "status": {"open"}, "revision": {"1"}, "task_effort": {"invalid"}, "ends_at": {"2030-02-03T12:00"}}
	c.Post("/giveaways/1", form).AssertUnprocessable().AssertSee("Pilih jenis tugas yang tersedia")
	form.Set("task_effort", "story")
	c.Post("/giveaways/1", form).AssertRedirect("/giveaways/1").AssertSee("Perlu unggah Story")
	c.Get("/tasks?effort=all").AssertOK().AssertDontSeeHTML(`class="task-group" aria-label="Perlu buat video"`).AssertSeeInOrder("Tugas Story", "Tugas perlu ditinjau", "Perlu unggah Story", "Tugas video")
}

func TestTaskFilterTabsShowOnlyTheSelectedGroup(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 2, 1, 0, 0, 0, 0, time.UTC))
	login(t, c)
	for _, fixture := range []struct{ title, effort string }{
		{"Program ringkas", "basic"}, {"Program cerita", "story"}, {"Program belum dinilai", ""},
	} {
		c.Post("/giveaways", url.Values{"title": {fixture.title}, "source_url": {"https://example.test/" + url.PathEscape(fixture.title)},
			"platform": {"instagram"}, "status": {"open"}, "task_effort": {fixture.effort}, "ends_at": {"2030-02-09T12:00"}, "time_zone": {"UTC"}}).AssertSee(fixture.title)
	}
	c.Get("/tasks?effort=all").AssertOK().AssertSeeHTML(`href="/tasks?effort=all" aria-current="page">Semua (3)</a>`).
		AssertSee("Program ringkas").AssertSee("Program cerita").AssertSee("Program belum dinilai")
	c.Get("/tasks").AssertOK().AssertSeeHTML(`href="/tasks?effort=basic" aria-current="page"`).
		AssertSee("Follow, like & komen (1)").AssertSee("Perlu unggah Story (1)").AssertSee("Perlu buat video (0)").
		AssertSee("Program ringkas").AssertDontSee("Program cerita").AssertDontSee("Program belum dinilai")
	c.Get("/tasks?effort=basic").AssertOK().AssertSeeHTML(`href="/tasks?effort=basic" aria-current="page"`).
		AssertSeeHTML(`action="/tasks/1?effort=basic"`).AssertSee("Program ringkas").AssertDontSee("Program cerita").AssertDontSee("Program belum dinilai")
	c.Get("/tasks?effort=story").AssertOK().AssertSee("Program cerita").AssertDontSee("Program ringkas")
	c.Get("/tasks?effort=ungrouped").AssertOK().AssertSee("Program belum dinilai").AssertDontSee("Program ringkas").AssertDontSee("Program cerita")
	c.Get("/tasks?effort=video").AssertOK().AssertSeeHTML(`href="/tasks?effort=video" aria-current="page"`).
		AssertSee("Tidak ada tugas untuk jenis ini").AssertSeeHTML(`href="/tasks?effort=all">lihat semua tugas`).AssertDontSee("Program cerita")
	c.Get("/tasks?effort=unknown").AssertOK().AssertSeeHTML(`href="/tasks?effort=basic" aria-current="page"`).
		AssertSee("Program ringkas").AssertDontSee("Program cerita")
	c.Post("/tasks/1?effort=basic", url.Values{"state": {"done"}}).AssertRedirect("/tasks?effort=basic").
		AssertSee("Follow, like & komen (1)").AssertSee("Semua tugas aktif untuk jenis ini sudah selesai").AssertSee("Batalkan selesai").AssertDontSee("Program cerita")
	c.Post("/tasks/1?effort=basic", url.Values{"state": {"pending"}}).AssertRedirect("/tasks?effort=basic").
		AssertSee("Program ringkas").AssertDontSee("Batalkan selesai")
	c.Get("/tasks?effort=all").AssertOK().AssertSee("Program ringkas").AssertSee("Program cerita")
}
