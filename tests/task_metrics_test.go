package tests

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/database/migrations"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

func TestTaskMetricsCombineAndPreserveFilters(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	login(t, c)
	for _, f := range []struct{ title, prize, winners, follows, effort, region string }{
		{"Selected giveaway", "2000000", "6", "3", "basic", "Indonesia"},
		{"Other winner range", "2000000", "11", "3", "basic", "Indonesia"},
		{"Other prize range", "1000000", "6", "3", "basic", "Indonesia"},
		{"Other follow range", "2000000", "6", "6", "basic", "Indonesia"},
		{"Other effort", "2000000", "6", "3", "story", "Indonesia"},
		{"Other region", "2000000", "6", "3", "basic", "Worldwide"},
		{"Unknown metrics", "", "", "", "basic", "Indonesia"},
	} {
		c.Post("/giveaways", url.Values{"title": {f.title}, "source_url": {"https://example.test/" + url.PathEscape(f.title)},
			"platform": {"instagram"}, "status": {"open"}, "task_effort": {f.effort}, "region": {f.region},
			"estimated_prize_idr": {f.prize}, "winner_count": {f.winners}, "required_follow_count": {f.follows},
			"ends_at": {"2030-02-01T12:00"}, "time_zone": {"UTC"}}).AssertSee(f.title)
	}
	const query = "?effort=basic&follows=3-5&prize=1m-10m&region=indonesia&winners=6-10"
	resp := c.Get("/tasks" + query).AssertOK().AssertSee("Selected giveaway").AssertDontSee("Other winner range").
		AssertDontSee("Other prize range").AssertDontSee("Other follow range").AssertDontSee("Other effort").AssertDontSee("Other region").AssertDontSee("Unknown metrics").
		AssertSee("Estimasi total hadiah").AssertSee("Total pemenang").AssertSee("Total follow yang diperlukan")
	if strings.Count(resp.Body, `aria-current="page"`) != 5 {
		t.Fatal("expected exactly one selected tab in each of five groups")
	}
	resp.AssertSeeHTML(`href="/tasks?effort=basic&amp;follows=3-5&amp;prize=1m-10m&amp;region=indonesia&amp;winners=gt-10">&gt;10 (1)</a>`).
		AssertSeeHTML(`action="/tasks/1?effort=basic&amp;follows=3-5&amp;prize=1m-10m&amp;region=indonesia&amp;winners=6-10"`)
	c.Post("/tasks/1"+query, url.Values{"state": {"done"}}).AssertRedirect("/tasks" + query).AssertSee("Batalkan selesai")
	c.WithHeader("X-Task-Results", "1").Post("/tasks/1"+query, url.Values{"state": {"pending"}}).
		AssertOK().AssertSeeHTML(`data-url="/tasks?effort=basic&amp;follows=3-5&amp;prize=1m-10m&amp;region=indonesia&amp;winners=6-10"`).AssertDontSeeHTML("<body")
	c.Get("/giveaways/1/edit").AssertOK().AssertSeeHTML(`name="estimated_prize_idr"`).AssertSeeHTML(`value="2000000"`).AssertSeeHTML(`name="required_follow_count"`)
	c.Post("/giveaways/1/classify"+query, url.Values{"revision": {"1"}, "task_effort": {"story"}}).AssertRedirect("/tasks" + query)
	c.Get("/giveaways/1/delete" + query).AssertOK().AssertSeeHTML(`follows=3-5`).AssertSeeHTML(`winners=6-10`)
	c.Get("/tasks?effort=basic&follows=1&winners=1").AssertOK().AssertSee("Tidak ada tugas untuk filter ini").AssertDontSee("Unknown metrics")
	c.Get("/tasks?effort=all").AssertOK().AssertSee("Unknown metrics")
}

func TestTaskMetricPaginationAndLegacyData(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	login(t, c)
	var last int64
	for i := 1; i <= models.PageSize+1; i++ {
		deadline := time.Date(2030, 2, 1, 0, 0, 0, 0, time.UTC).Unix() + int64(i)
		winners := int64(10)
		id, err := actions.Save(c.Context(), models.Giveaway{Title: fmt.Sprintf("Legacy filtered %02d", i), SourceURL: fmt.Sprintf("https://example.test/legacy-%d", i),
			Platform: "instagram", Status: "open", TaskEffort: "basic", Region: "Indonesia", TimeZone: "UTC", DeadlineUnix: &deadline,
			PrizeValue: "Rp200.000 per pemenang", WinnerCount: &winners, EntrySteps: "Follow @brand_a dan @brand_b. Like dan tag 3 teman @friend."}, nil)
		if err != nil {
			t.Fatal(err)
		}
		last = id
	}
	const query = "?effort=basic&follows=2&prize=1m-10m&region=indonesia&winners=6-10"
	c.Get("/tasks" + query).AssertOK().AssertSee("1–24 dari 25").AssertDontSee("Legacy filtered 25").
		AssertSeeHTML(`page=2&amp;prize=1m-10m&amp;region=indonesia&amp;winners=6-10`)
	c.Get("/tasks" + query + "&page=2").AssertOK().AssertSee("Legacy filtered 25").AssertDontSee("Legacy filtered 24")
	c.Post(fmt.Sprintf("/tasks/%d%s&page=2", last, query), url.Values{"state": {"done"}}).
		AssertRedirect("/tasks?effort=basic&follows=2&page=2&prize=1m-10m&region=indonesia&winners=6-10")
	g, err := actions.Find(c.Context(), last)
	if err != nil {
		t.Fatal(err)
	}
	if g.EstimatedPrizeIDR != nil || g.RequiredFollowCount != nil || g.PrizeValue != "Rp200.000 per pemenang" || g.EntrySteps != "Follow @brand_a dan @brand_b. Like dan tag 3 teman @friend." || g.Revision != 1 {
		t.Fatal("read-time inference rewrote legacy data")
	}
}

func TestTaskMetricValidationAndStorage(t *testing.T) {
	for _, field := range []string{"estimated_prize_idr", "required_follow_count"} {
		for _, invalid := range []string{"-1", "1.5", "no", "9223372036854775808"} {
			c := newWorkspace(t)
			login(t, c)
			c.Post("/giveaways", url.Values{"title": {"Invalid"}, "source_url": {"https://example.test/invalid"}, "platform": {"instagram"}, "status": {"draft"}, field: {invalid}}).AssertStatus(422)
			count, err := db.SelectOne[int](c.Context(), "SELECT count(*) FROM giveaways")
			if err != nil || count != 0 {
				t.Fatal("invalid metric was stored", err)
			}
		}
	}
	c := newWorkspace(t)
	login(t, c)
	form := url.Values{"title": {"Metadata round trip"}, "source_url": {"https://example.test/metrics"}, "platform": {"instagram"}, "status": {"draft"},
		"estimated_prize_idr": {"1500000"}, "required_follow_count": {"0"}, "winner_count": {"6"}, "prize_value": {"Unchanged raw value"}}
	c.Post("/giveaways", form).AssertSee("Metadata round trip")
	g, err := actions.Find(c.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if g.EstimatedPrizeIDR == nil || *g.EstimatedPrizeIDR != 1500000 || g.RequiredFollowCount == nil || *g.RequiredFollowCount != 0 {
		t.Fatal("metrics did not round trip")
	}
	form.Set("revision", "1")
	form.Set("estimated_prize_idr", "")
	form.Set("required_follow_count", "")
	c.Post("/giveaways/1", form).AssertSee("Metadata round trip")
	g, err = actions.Find(c.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if g.EstimatedPrizeIDR != nil || g.RequiredFollowCount != nil || g.PrizeValue != "Unchanged raw value" {
		t.Fatal("clearing metrics changed original details")
	}
}

func TestTaskMetricMigrationPreservesExistingRows(t *testing.T) {
	c := newWorkspace(t)
	login(t, c)
	for _, query := range []string{
		"ALTER TABLE giveaways DROP COLUMN estimated_prize_idr",
		"ALTER TABLE giveaways DROP COLUMN required_follow_count",
		`INSERT INTO giveaways(id,title,organizer,source_url,platform,status,summary,prizes,prize_value,winner_count,eligibility,region,entry_steps,starts_at,ends_at,announced_at,time_zone,rules_url,results_url,winner_details,notes,created_at,updated_at)
   VALUES(1,'Original','Organizer','https://example.test/original','instagram','draft','','Original prize','Rp100.000',6,'','Indonesia','Follow @original','','2030-01-01T00:00','','UTC','','','','Original notes','2029-01-01','2029-01-01')`,
		"INSERT INTO giveaway_tasks(member,giveaway_id,completed_at) VALUES('jyo',1,123456)",
	} {
		if _, err := db.Exec(c.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	before, err := actions.Find(c.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	var metricMigration db.Migration
	for _, migration := range migrations.All {
		if migration.Name == "0001_01_01_000012_add_task_metrics" {
			metricMigration = migration
		}
	}
	if metricMigration.Run == nil {
		t.Fatal("task metric migration not registered")
	}
	if err := metricMigration.Run(c.Context()); err != nil {
		t.Fatal(err)
	}
	after, err := actions.Find(c.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if before.Title != after.Title || before.PrizeValue != after.PrizeValue || before.EntrySteps != after.EntrySteps || before.EndsAt != after.EndsAt || before.Revision != after.Revision || !before.UpdatedAt.Equal(after.UpdatedAt) || after.EstimatedPrizeIDR != nil || after.RequiredFollowCount != nil {
		t.Fatal("migration rewrote legacy metadata")
	}
	completed, err := db.SelectOne[int64](c.Context(), "SELECT completed_at FROM giveaway_tasks WHERE giveaway_id=1 AND member='jyo'")
	if err != nil || completed != 123456 {
		t.Fatal("migration changed completion history", err)
	}
}
