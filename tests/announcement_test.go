package tests

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/database/migrations"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

func TestAnnouncementScheduleOverridesFallbackInEveryQueueTab(t *testing.T) {
	for _, spec := range []struct {
		name, zone, announced, status string
		deadline                      int64
		eligible                      bool
	}{
		{"Jadwal besok", "Asia/Jakarta", "2030-01-03T07:00", "open", -172800, false},
		{"Batas tepat WIB", "Asia/Jakarta", "2030-01-02T07:00", "open", -172800, true},
		{"Batas tepat WITA", "Asia/Makassar", "2030-01-02T08:00", "open", -172800, true},
		{"Batas tepat WIT", "Asia/Jayapura", "2030-01-02T09:00", "open", -172800, true},
		{"Satu menit lagi", "UTC", "2030-01-02T00:01", "closed", -172800, false},
		{"Satu menit lalu", "UTC", "2030-01-01T23:59", "archived", -172800, true},
		{"Sebelum fallback", "UTC", "", "open", -86399, false},
		{"Tepat fallback", "UTC", "", "open", -86400, true},
		{"Setelah fallback", "UTC", "", "open", -86401, true},
		{"Belum berakhir", "UTC", "", "open", 1, false},
		{"Jadwal draf", "UTC", "2030-01-01T23:59", "draft", -172800, false},
		{"Jadwal batal", "UTC", "2030-01-01T23:59", "cancelled", -172800, false},
	} {
		t.Run(spec.name, func(t *testing.T) {
			c := newWorkspace(t)
			c.TravelTo(resultNow)
			deadline := resultNow.Unix() + spec.deadline
			g := models.Giveaway{Title: spec.name, SourceURL: "https://example.test/schedule", Platform: "instagram", Status: spec.status,
				TimeZone: spec.zone, DeadlineUnix: &deadline, AnnouncedAt: spec.announced}
			id, err := actions.Save(c.Context(), g, nil)
			if err != nil {
				t.Fatal(err)
			}
			resultDone(t, c, id, "devi")
			login(t, c)
			for _, state := range []string{"outstanding", "pending", "all"} {
				res := c.Get("/hasil?state=" + state).AssertOK()
				if strings.Contains(res.Body, spec.name) != spec.eligible {
					t.Fatalf("wrong visibility for %s on %s", spec.name, state)
				}
			}
			if spec.status == "open" || spec.status == "closed" || spec.status == "archived" {
				f := actions.ResultInput{Revision: 1, State: "waiting", TeamOutcome: "unknown"}
				if spec.deadline < 0 {
					if err := actions.SaveResult(c.Context(), id, "jyo", f); err != nil {
						t.Fatal(err)
					}
					res := c.Get("/hasil?state=waiting").AssertOK()
					if strings.Contains(res.Body, spec.name) != spec.eligible {
						t.Fatal("waiting tab bypassed schedule gate")
					}
				}
			}
		})
	}
}

func TestAnnouncementQueueOrderingCountsAndKnownDatesWithoutDeadline(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	for i, spec := range []struct {
		title, schedule string
		deadline        int64
	}{
		{"Tenggat lebih awal pengumuman belakangan", "2030-01-01T23:00", -259200},
		{"Pengumuman lebih awal", "2030-01-01T22:00", -172800},
		{"Tidak memiliki tenggat tetapi ada jadwal", "2030-01-01T21:00", 0},
		{"Tidak memiliki tanggal apa pun", "", 0},
		{"Jadwal mendatang walaupun hasil tercatat", "2030-01-03T00:00", -172800},
	} {
		g := models.Giveaway{Title: spec.title, SourceURL: fmt.Sprintf("https://example.test/order/%d", i), Platform: "instagram", Status: "closed", TimeZone: "UTC", AnnouncedAt: spec.schedule}
		if spec.deadline != 0 {
			n := resultNow.Unix() + spec.deadline
			g.DeadlineUnix = &n
		}
		id, err := actions.Save(c.Context(), g, nil)
		if err != nil {
			t.Fatal(err)
		}
		resultDone(t, c, id, "jyo")
		if i == 4 {
			if err := actions.SaveResult(c.Context(), id, "jyo", actions.ResultInput{Revision: 1, State: "recorded", TeamOutcome: "unknown", WinnerDetails: "@resmi", ResultsURL: "https://example.test/proof"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	login(t, c)
	c.Get("/hasil?state=all").AssertOK().AssertSee("Semua (3)").AssertSeeInOrder("Tidak memiliki tenggat tetapi ada jadwal", "Pengumuman lebih awal", "Tenggat lebih awal pengumuman belakangan").
		AssertDontSee("Tidak memiliki tanggal apa pun").AssertDontSee("Jadwal mendatang walaupun hasil tercatat").AssertSee("Mulai cek pemenang")
	c.Get("/hasil?state=recorded").AssertOK().AssertSee("Pemenang dicatat (0)").AssertDontSee("Jadwal mendatang walaupun hasil tercatat")
	// A programme with no team completion never enters the queue, even if due.
	id := resultGiveaway(t, c, "Tidak ada peserta", "closed", nil)
	c.Get(fmt.Sprintf("/giveaways/%d/results", id)).AssertOK()
}

func TestEditAnnouncementOnResultFormPreservesOtherDataAndSupportsOldForms(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past := resultNow.Add(-72 * time.Hour).Unix()
	id := resultGiveaway(t, c, "Jadwal dapat diperbarui", "open", &past)
	resultDone(t, c, id, "ersa")
	before, err := actions.Find(c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	loginAs(t, c, "devi", "Devi")
	path := fmt.Sprintf("/giveaways/%d/results", id)
	c.Get(path).AssertOK().AssertSeeHTML(`name="announced_at"`).AssertSee("Asia/Makassar").AssertSee("perkiraan 24 jam")
	f := resultForm(1, "waiting")
	f.Set("announced_at", "2030-01-03T08:00")
	c.Post(path, f).AssertRedirect(path + "?saved=1").AssertSeeHTML(`value="2030-01-03T08:00"`)
	c.Get("/hasil?state=all").AssertOK().AssertSee("Semua (0)").AssertDontSee("Jadwal dapat diperbarui")
	after, err := actions.Find(c.Context(), id)
	if err != nil || after.AnnouncedUnix == nil || *after.AnnouncedUnix != resultNow.Add(24*time.Hour).Unix() {
		t.Fatal("schedule was not saved in programme zone", after, err)
	}
	before.Revision, before.UpdatedAt = after.Revision, after.UpdatedAt
	before.AnnouncedAt, before.AnnouncedUnix = after.AnnouncedAt, after.AnnouncedUnix
	before.ResultsURL, before.WinnerDetails = after.ResultsURL, after.WinnerDetails
	if !reflect.DeepEqual(before, after) {
		t.Fatal("schedule edit changed unrelated programme data")
	}
	// An older browser form has no schedule field: do not erase the known date.
	f.Del("announced_at")
	f.Set("revision", "2")
	c.Post(path, f).AssertRedirect(path + "?saved=1").AssertSeeHTML(`value="2030-01-03T08:00"`)
	c.TravelTo(resultNow.Add(24 * time.Hour))
	loginAs(t, c, "devi", "Devi") // The previous session expired during time travel.
	c.Get("/hasil").AssertOK().AssertSee("Jadwal dapat diperbarui").AssertSee("3 Januari 2030 · 08:00")
	c.TravelTo(resultNow)
	f.Set("revision", "3")
	for _, invalid := range []string{"bad-date", "2029-12-28T08:00", "2030-02-30T08:00", "2030-01-03T08:00<script>"} {
		f.Set("announced_at", invalid)
		c.Post(path, f).AssertUnprocessable().AssertDontSeeHTML("<script>")
	}
	g, err := actions.Find(c.Context(), id)
	if err != nil || g.Revision != 3 || g.AnnouncedAt != "2030-01-03T08:00" {
		t.Fatal("invalid schedule changed data", err)
	}
	f.Set("announced_at", "")
	c.Post(path, f).AssertRedirect(path + "?saved=1").AssertSee("perkiraan 24 jam")
	c.Get("/hasil").AssertOK().AssertSee("Jadwal dapat diperbarui")
	f.Set("announced_at", "2030-01-04T08:00") // Stale schedule must not overwrite the clear.
	c.Post(path, f).AssertStatus(409)
	g, err = actions.Find(c.Context(), id)
	if err != nil || g.AnnouncedAt != "" || g.AnnouncedUnix != nil {
		t.Fatal("stale schedule overwrote fallback", err)
	}
	done, err := db.SelectOne[int](c.Context(), `SELECT count(*) FROM giveaway_tasks WHERE giveaway_id=? AND completed_at IS NOT NULL`, id)
	if err != nil || done != 1 {
		t.Fatal("schedule edit changed completion", err)
	}
}

func TestCatalogueAnnouncementSaveAndTimezoneChanges(t *testing.T) {
	c := newWorkspace(t)
	login(t, c)
	f := url.Values{"title": {"Tanggal dari editor"}, "source_url": {"https://example.test/editor"}, "platform": {"instagram"}, "status": {"closed"},
		"time_zone": {"Asia/Jakarta"}, "ends_at": {"2030-01-01T07:00"}, "announced_at": {"2030-01-02T07:00"}}
	c.Post("/giveaways", f).AssertRedirect("/giveaways/1")
	g, err := actions.Find(c.Context(), 1)
	if err != nil || g.AnnouncedUnix == nil || *g.AnnouncedUnix != resultNow.Unix() {
		t.Fatal("catalogue did not derive announcement", err)
	}
	f.Set("revision", "1")
	f.Set("time_zone", "Asia/Makassar")
	c.Post("/giveaways/1", f).AssertRedirect("/giveaways/1")
	g, err = actions.Find(c.Context(), 1)
	if err != nil || g.AnnouncedUnix == nil || *g.AnnouncedUnix != resultNow.Add(-time.Hour).Unix() {
		t.Fatal("changing zone did not recompute announcement", err)
	}
}

func TestAnnouncementMigrationBackfillsOnlyDerivedDateAndPreservesHistory(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past := resultNow.Add(-72 * time.Hour).Unix()
	id := resultGiveaway(t, c, "Program lama", "open", &past)
	resultDone(t, c, id, "jyo")
	if err := actions.CreateSocialAccount(c.Context(), "jyo", "instagram", "akun_arsip"); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO giveaway_account_tasks(account_id,giveaway_id,completed_at) VALUES(1,1,12345)`,
		`UPDATE social_accounts SET archived_at=12345`,
		`INSERT INTO account_task_exclusions(account_id,task_effort) VALUES(1,'story')`,
		`INSERT INTO labels(name,name_key) VALUES('Lama','lama')`,
		`INSERT INTO giveaway_labels(giveaway_id,label_id) VALUES(1,1)`,
		`UPDATE giveaways SET announced_at='2030-01-02T08:00',results_url='https://example.test/proof',winner_details='@pemenang_lama'`,
		`INSERT INTO giveaway_results(giveaway_id,state,team_outcome,notes,checked_by,checked_at) VALUES(1,'recorded','won','Bukti lama','jyo',12345)`,
	} {
		if _, err := db.Exec(c.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	bad := resultGiveaway(t, c, "Tanggal lama tidak valid", "closed", &past)
	if _, err := db.Exec(c.Context(), `UPDATE giveaways SET announced_at='tidak-valid' WHERE id=?`, bad); err != nil {
		t.Fatal(err)
	}
	resultDone(t, c, bad, "jyo")
	before, err := actions.Find(c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	// Recreate only the old schema in the isolated in-memory test database.
	if _, err := db.Exec(c.Context(), `ALTER TABLE giveaways DROP COLUMN announced_unix`); err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations.All {
		if m.Name == "0001_01_01_000014_add_announcement_schedule" {
			if err := m.Run(c.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	after, err := actions.Find(c.Context(), id)
	if err != nil || after.AnnouncedUnix == nil || *after.AnnouncedUnix != resultNow.Unix() {
		t.Fatal("migration did not respect WITA", err)
	}
	before.AnnouncedUnix = after.AnnouncedUnix
	if !reflect.DeepEqual(before, after) {
		t.Fatal("migration changed legacy fields, labels or revision")
	}
	for _, query := range []string{
		`SELECT count(*) FROM giveaway_account_tasks WHERE completed_at=12345`,
		`SELECT count(*) FROM social_accounts WHERE handle='akun_arsip' AND archived_at=12345`,
		`SELECT count(*) FROM account_task_exclusions WHERE task_effort='story'`,
		`SELECT count(*) FROM giveaway_tasks WHERE member='jyo' AND completed_at IS NOT NULL AND giveaway_id=1`,
		`SELECT count(*) FROM giveaway_results WHERE giveaway_id=1 AND state='recorded' AND team_outcome='won' AND checked_at=12345 AND notes='Bukti lama'`,
		`SELECT count(*) FROM giveaways WHERE announced_at='tidak-valid' AND announced_unix IS NULL`,
	} {
		n, err := db.SelectOne[int](c.Context(), query)
		if err != nil || n != 1 {
			t.Fatal("migration changed data", query, n, err)
		}
	}
	login(t, c)
	c.Get("/hasil?state=all").AssertOK().AssertSee("Program lama").AssertSee("Ada anggota tim menang").AssertSee("@akun_arsip").AssertDontSee("Tanggal lama tidak valid")
}
