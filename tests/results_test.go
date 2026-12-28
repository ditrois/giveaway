package tests

import (
	"errors"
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
	"go.laravel.com/laraveltest"
)

var resultNow = time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)

func resultGiveaway(t *testing.T, c *laraveltest.Client, title, status string, deadline *int64) int64 {
	t.Helper()
	g := models.Giveaway{Title: title, Status: status, Platform: "instagram", SourceURL: "https://example.test/" + url.PathEscape(title), TimeZone: "Asia/Makassar", DeadlineUnix: deadline, TaskEffort: "basic", Notes: "Catatan asli", EntrySteps: "Aturan asli"}
	if deadline != nil {
		g.EndsAt = time.Unix(*deadline, 0).In(time.FixedZone("WITA", 8*3600)).Format("2006-01-02T15:04")
	}
	id, err := actions.Save(c.Context(), g, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func resultDone(t *testing.T, c *laraveltest.Client, id int64, member string) {
	t.Helper()
	if _, err := db.Exec(c.Context(), `INSERT INTO giveaway_tasks(member,giveaway_id,completed_at) VALUES(?,?,?)`, member, id, resultNow.Add(-2*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
}

func resultForm(revision int, state string) url.Values {
	return url.Values{"revision": {fmt.Sprint(revision)}, "state": {state}, "team_outcome": {"unknown"}, "winner_details": {"@pemenang_satu — voucher\n@pemenang_dua — produk"}, "results_url": {"https://instagram.com/p/ResultProof?share=tracking"}, "notes": {"Pengumuman resmi sudah diperiksa"}}
}

func TestResultQueueUsesAnyCompletedMemberAndKeepsArchivedHistory(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past := resultNow.Add(-48 * time.Hour).Unix()
	id := resultGiveaway(t, c, "Program bersama", "open", &past)
	resultDone(t, c, id, "prema")
	for _, handle := range []string{"ersa_utama", "ersa_kedua"} {
		if err := actions.CreateSocialAccount(c.Context(), "ersa", "instagram", handle); err != nil {
			t.Fatal(err)
		}
	}
	accounts, err := db.Select[int64](c.Context(), `SELECT id FROM social_accounts ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range accounts {
		if _, err := db.Exec(c.Context(), `INSERT INTO giveaway_account_tasks(account_id,giveaway_id,completed_at) VALUES(?,?,?)`, account, id, resultNow.Unix()-7200); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(c.Context(), `UPDATE social_accounts SET archived_at=? WHERE id=?`, past, accounts[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), `INSERT INTO account_task_exclusions(account_id,task_effort) VALUES(?,'basic')`, accounts[1]); err != nil {
		t.Fatal(err)
	}
	// A single completed account is enough even when another account remains pending.
	one := resultGiveaway(t, c, "Satu akun cukup", "open", &past)
	if _, err := db.Exec(c.Context(), `INSERT INTO giveaway_account_tasks(account_id,giveaway_id,completed_at) VALUES(?,?,?),(?,?,NULL)`, accounts[0], one, past, accounts[1], one); err != nil {
		t.Fatal(err)
	}
	login(t, c)
	res := c.Get("/hasil").AssertOK().AssertSee("Perlu dicek (2)").AssertSee("Program bersama").AssertSee("2 anggota pernah selesai").AssertSee("Satu akun cukup")
	res.AssertSee("Akun yang pernah selesai").AssertSee("@ersa_utama").AssertSee("@ersa_kedua").AssertSee("Prema").AssertSee("riwayat lama tanpa akun tertentu")
	if strings.Count(res.Body, fmt.Sprintf(`href="/giveaways/%d/results"`, id)) != 1 {
		t.Fatal("giveaway duplicated in shared queue")
	}
	rows, _, _, err := actions.ResultTasks(c.Context(), "all", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		want := 3
		if row.ID == one {
			want = 1
		}
		if len(row.Participants) != want {
			t.Fatalf("giveaway %d has %d participants, want %d", row.ID, len(row.Participants), want)
		}
		for _, participant := range row.Participants {
			if participant.GiveawayID != row.ID || (row.ID == one && participant.Handle != "ersa_utama") {
				t.Fatalf("wrong account on giveaway %d: %+v", row.ID, participant)
			}
		}
	}
	c.Get(fmt.Sprintf("/giveaways/%d/results", id)).AssertOK().AssertSee("Prema").AssertSee("@ersa_utama").AssertSee("@ersa_kedua").AssertSee("Belum diketahui")
	// It is the same queue for a member who has never participated.
	c.Post("/logout", nil)
	loginAs(t, c, "devi", "Devi")
	c.Get("/hasil").AssertOK().AssertSee("Program bersama").AssertSee("Perlu dicek (2)").AssertSee("@ersa_utama").AssertSee("@ersa_kedua")
}

func TestResultQueueEligibilityAndDeadlineBoundary(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past, future, boundary := resultNow.Unix()-86401, resultNow.Unix()-86399, resultNow.Unix()-86400
	for _, spec := range []struct {
		title, status  string
		deadline       *int64
		done, eligible bool
	}{
		{"Lewat", "open", &past, true, true}, {"Tepat tenggat", "open", &boundary, true, true},
		{"Masih buka", "open", &future, true, false}, {"Tanpa tenggat", "open", nil, true, false},
		{"Ditutup tanpa jadwal", "closed", nil, true, false}, {"Diumumkan tanpa jadwal", "announced", nil, true, false},
		{"Arsip lampau", "archived", &past, true, true}, {"Arsip mendatang", "archived", &future, true, false},
		{"Draf lampau", "draft", &past, true, false}, {"Dibatalkan", "cancelled", &past, true, false},
		{"Segera dibuka", "upcoming", &past, true, false}, {"Belum ikut", "open", &past, false, false},
	} {
		id := resultGiveaway(t, c, spec.title, spec.status, spec.deadline)
		if spec.done {
			resultDone(t, c, id, "ersa")
		}
		rows, _, _, err := actions.ResultTasks(c.Context(), "all", 1)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, row := range rows {
			if row.ID == id {
				found = true
			}
		}
		if found != spec.eligible {
			t.Fatalf("eligibility %s: got %v want %v", spec.title, found, spec.eligible)
		}
	}
	undone := resultGiveaway(t, c, "Penyelesaian dibatalkan", "open", &past)
	if _, err := db.Exec(c.Context(), `INSERT INTO giveaway_tasks(member,giveaway_id,completed_at) VALUES('jyo',?,NULL)`, undone); err != nil {
		t.Fatal(err)
	}
	deleted := resultGiveaway(t, c, "Program dihapus", "open", &past)
	resultDone(t, c, deleted, "jyo")
	if _, err := db.Exec(c.Context(), `UPDATE giveaways SET deleted_at=? WHERE id=?`, past, deleted); err != nil {
		t.Fatal(err)
	}
	login(t, c)
	c.Get("/hasil").AssertOK().AssertSee("Semua (3)").AssertDontSee("Penyelesaian dibatalkan").AssertDontSee("Program dihapus").AssertSeeInOrder("Lewat", "Arsip lampau", "Tepat tenggat")
	c.Get("/giveaways/999/results").AssertNotFound()
	c.Get(fmt.Sprintf("/giveaways/%d/results", deleted)).AssertNotFound()
}

func TestRecordResultPreservesProgramAndProgressAndTracksChecker(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past := resultNow.Unix() - 172800
	id := resultGiveaway(t, c, "Hasil multi pemenang", "open", &past)
	resultDone(t, c, id, "jyo")
	before, err := actions.Find(c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	loginAs(t, c, "devi", "Devi")
	f := resultForm(1, "recorded")
	f.Set("team_outcome", "won")
	f.Set("checked_by", "jyo") // Must use the signed-in name, not user-supplied attribution.
	path := fmt.Sprintf("/giveaways/%d/results", id)
	c.Post(path, f).AssertRedirect(path + "?saved=1").AssertSee("Hasil pemeriksaan disimpan").AssertSee("Terakhir diperiksa oleh Devi").AssertSee("2 Januari 2030 · 07:00 WIB")
	c.Get("/hasil").AssertOK().AssertSee("Perlu dicek (0)").AssertDontSee("Hasil multi pemenang")
	c.Get("/hasil?state=recorded").AssertOK().AssertSee("Hasil multi pemenang").AssertSee("Ada anggota tim menang")
	c.Get(fmt.Sprintf("/giveaways/%d", id)).AssertOK().AssertSee("@pemenang_satu").AssertSee("@pemenang_dua").AssertSee("Terakhir diperiksa oleh Devi")
	after, err := actions.Find(c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != 2 || after.ResultsURL != "https://www.instagram.com/p/ResultProof/" {
		t.Fatalf("incorrect saved result: %+v", after)
	}
	before.Revision, before.UpdatedAt, before.ResultsURL, before.WinnerDetails = after.Revision, after.UpdatedAt, after.ResultsURL, after.WinnerDetails
	if !reflect.DeepEqual(before, after) {
		t.Fatal("result save changed unrelated giveaway metadata")
	}
	done, err := db.SelectOne[int64](c.Context(), `SELECT completed_at FROM giveaway_tasks WHERE giveaway_id=?`, id)
	if err != nil || done != resultNow.Add(-2*time.Hour).Unix() {
		t.Fatal("completion changed", err)
	}
	review, err := actions.FindResult(c.Context(), id)
	if err != nil || review.CheckedBy != "devi" || review.CheckedAt != resultNow.Unix() || review.TeamOutcome != "won" {
		t.Fatal("incorrect checker/time/outcome", review, err)
	}
}

func TestResultWaitingUnavailableAndReopenRemainEditable(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past := resultNow.Unix() - 172800
	id := resultGiveaway(t, c, "Menunggu hasil", "open", &past)
	resultDone(t, c, id, "ersa")
	loginAs(t, c, "prema", "Prema")
	path := fmt.Sprintf("/giveaways/%d/results", id)
	f := resultForm(1, "waiting")
	f.Set("winner_details", "")
	f.Set("results_url", "")
	c.Post(path, f).AssertRedirect(path + "?saved=1").AssertSee("Program tetap di antrean Perlu dicek")
	c.Get("/hasil").AssertOK().AssertSee("Menunggu hasil").AssertSee("Belum diumumkan (1)")
	c.Get("/hasil?state=pending").AssertOK().AssertDontSee("Menunggu hasil")
	f.Set("revision", "2")
	f.Set("state", "unavailable")
	f.Set("notes", "Story pengumuman tidak lagi tersedia")
	c.Post(path, f).AssertRedirect(path + "?saved=1")
	c.Get("/hasil").AssertOK().AssertDontSee("Menunggu hasil")
	c.Get("/hasil?state=unavailable").AssertOK().AssertSee("Menunggu hasil")
	f.Set("revision", "3")
	f.Set("state", "pending")
	c.Post(path, f).AssertRedirect(path + "?saved=1")
	c.Get("/hasil").AssertOK().AssertSee("Menunggu hasil")
}

func TestResultValidationAuthorizationAndEscaping(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past := resultNow.Unix() - 172800
	id := resultGiveaway(t, c, "Validasi hasil", "closed", &past)
	path := fmt.Sprintf("/giveaways/%d/results", id)
	c.Get("/hasil").AssertRedirect("/login")
	c.Get(path).AssertRedirect("/login")
	c.Post(path, resultForm(1, "recorded")).AssertStatus(401)
	loginAs(t, c, "ersa", "Ersa")
	c.WithHeader("Sec-Fetch-Site", "cross-site").Post(path, resultForm(1, "recorded")).AssertStatus(419)
	for _, spec := range []struct{ key, value string }{
		{"state", "invalid"}, {"team_outcome", "invalid"}, {"winner_details", ""}, {"results_url", ""},
		{"results_url", "javascript:alert(1)"}, {"results_url", "https://user:secret@example.test/results"},
		{"results_url", strings.Repeat("x", 2049)}, {"winner_details", strings.Repeat("x", 4001)}, {"notes", strings.Repeat("x", 4001)},
	} {
		f := resultForm(1, "recorded")
		f.Set(spec.key, spec.value)
		c.Post(path, f).AssertUnprocessable()
	}
	f := resultForm(1, "unavailable")
	f.Set("notes", "")
	c.Post(path, f).AssertUnprocessable().AssertSee("Jelaskan mengapa")
	f = resultForm(1, "waiting")
	f.Set("team_outcome", "not_won")
	c.Post(path, f).AssertUnprocessable().AssertSee("Hasil tim hanya dapat ditentukan")
	f = resultForm(1, "recorded")
	f.Set("revision", "0")
	c.Post(path, f).AssertStatus(400)
	c.Get("/hasil?state=bad").AssertStatus(400)
	g, err := actions.Find(c.Context(), id)
	if err != nil || g.Revision != 1 {
		t.Fatal("invalid input changed data", err)
	}
	f = resultForm(1, "recorded")
	f.Set("winner_details", "<script>alert('unsafe')</script>\n@akun_publik")
	c.Post(path, f).AssertRedirect(path + "?saved=1").AssertDontSeeHTML("<script>alert('unsafe')</script>")
	c.Get(fmt.Sprintf("/giveaways/%d", id)).AssertOK().AssertDontSeeHTML("<script>alert('unsafe')</script>")
	// Ended programmes without completions can be recorded through the catalogue,
	// but are not added to the team research queue.
	c.Get("/hasil?state=all").AssertOK().AssertSee("Semua (0)")
	future := resultNow.Unix() + 1
	next := resultGiveaway(t, c, "Pasca validasi", "open", &future)
	c.Get(fmt.Sprintf("/giveaways/%d/results", next)).AssertNotFound()
	c.Post(fmt.Sprintf("/giveaways/%d/results", next), resultForm(1, "recorded")).AssertStatus(409)
}

func TestResultConflictRollbackAndCatalogueResultChanges(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past := resultNow.Unix() - 172800
	id := resultGiveaway(t, c, "Konflik hasil", "open", &past)
	resultDone(t, c, id, "devi")
	login(t, c)
	path := fmt.Sprintf("/giveaways/%d/results", id)
	f := resultForm(1, "recorded")
	f.Set("team_outcome", "not_won")
	c.Post(path, f).AssertRedirect(path + "?saved=1")
	f.Set("winner_details", "@penimpa")
	c.Post(path, f).AssertStatus(409).AssertSee("Muat ulang halaman sebelum menyimpan kembali").AssertSee("@penimpa")
	g, err := actions.Find(c.Context(), id)
	if err != nil || strings.Contains(g.WinnerDetails, "penimpa") {
		t.Fatal("stale result overwrote winners", err)
	}
	// A failed review insert must roll back the shared catalogue update as well.
	invalid := actions.ResultInput{Revision: g.Revision, State: "recorded", TeamOutcome: "unknown", ResultsURL: g.ResultsURL, WinnerDetails: "@rolled_back"}
	if err := actions.SaveResult(c.Context(), id, "not-a-member", invalid); err == nil {
		t.Fatal("invalid member accepted")
	}
	after, err := actions.Find(c.Context(), id)
	if err != nil || !reflect.DeepEqual(g, after) {
		t.Fatal("failed result transaction changed giveaway", err)
	}
	// Stale full-editor writes must not invalidate a good review.
	stale := g
	stale.Revision = 1
	stale.WinnerDetails = "Stale catalogue text"
	if _, err := actions.Save(c.Context(), stale, nil); !errors.Is(err, actions.ErrStale) {
		t.Fatal("expected stale catalogue error", err)
	}
	review, err := actions.FindResult(c.Context(), id)
	if err != nil || review.State != "recorded" || review.TeamOutcome != "not_won" {
		t.Fatal("stale catalogue write invalidated review", review, err)
	}
	g.Notes = "Only general notes changed"
	if _, err := actions.Save(c.Context(), g, nil); err != nil {
		t.Fatal(err)
	}
	review, err = actions.FindResult(c.Context(), id)
	if err != nil || review.State != "recorded" {
		t.Fatal("unrelated edit invalidated review", err)
	}
	g, err = actions.Find(c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	g.WinnerDetails = "@hasil_dikoreksi"
	if _, err := actions.Save(c.Context(), g, nil); err != nil {
		t.Fatal(err)
	}
	review, err = actions.FindResult(c.Context(), id)
	if err != nil || review.State != "pending" || review.TeamOutcome != "unknown" || review.Notes == "" {
		t.Fatal("changed evidence did not reopen review while preserving notes", review, err)
	}
}

func TestResultPaginationCountsFiltersAndClamping(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	for i := 0; i < models.PageSize+1; i++ {
		deadline := resultNow.Add(-time.Duration(i+25) * time.Hour).Unix()
		id := resultGiveaway(t, c, fmt.Sprintf("Pemeriksaan %02d", i), "open", &deadline)
		resultDone(t, c, id, "prema")
	}
	// An ended programme awaiting its official announcement must not inflate
	// counts or displace an eligible row from either page, even on the all tab.
	past := resultNow.Add(-48 * time.Hour).Unix()
	next, err := actions.Save(c.Context(), models.Giveaway{Title: "Pengumuman masih nanti", SourceURL: "https://example.test/future-announcement",
		Platform: "instagram", Status: "open", TimeZone: "UTC", DeadlineUnix: &past, AnnouncedAt: "2030-01-03T00:00"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	resultDone(t, c, next, "ersa")
	login(t, c)
	c.Get("/hasil?state=all").AssertOK().AssertSee("Semua (25)").AssertDontSee("Pengumuman masih nanti")
	c.Get("/hasil?state=pending").AssertOK().AssertSee("Belum diperiksa (25)").AssertSeeInOrder("Pemeriksaan 24", "Pemeriksaan 01").AssertDontSee("Pemeriksaan 00").AssertSeeHTML(`page=2&amp;state=pending`)
	c.Get("/hasil?state=pending&page=2").AssertOK().AssertSee("Pemeriksaan 00").AssertDontSee("Pemeriksaan 01")
	c.Get("/hasil?state=pending&page=999999").AssertOK().AssertSee("Pemeriksaan 00")
	rows, _, _, err := actions.ResultTasks(c.Context(), "pending", 2)
	if err != nil || len(rows) != 1 || len(rows[0].Participants) != 1 || rows[0].Participants[0].Member != "prema" || rows[0].Participants[0].GiveawayID != rows[0].ID {
		t.Fatalf("wrong participants on paginated results: %+v, %v", rows, err)
	}
	for i := 1; i <= models.PageSize+1; i++ {
		f := actions.ResultInput{Revision: 1, State: "waiting", TeamOutcome: "unknown"}
		if err := actions.SaveResult(c.Context(), int64(i), "jyo", f); err != nil {
			t.Fatal(err)
		}
	}
	c.Get("/hasil?state=pending&page=2").AssertOK().AssertSee("Tidak ada program pada filter ini").AssertSee("Belum diumumkan (25)")
	c.Get("/hasil?state=waiting&page=2").AssertOK().AssertSee("Pemeriksaan 00").AssertSeeHTML(`state=waiting`)
}

func TestResultMigrationPreservesLegacyCatalogueAndAccountSettings(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(resultNow)
	past := resultNow.Unix() - 172800
	id := resultGiveaway(t, c, "Data sebelum migrasi", "announced", &past)
	resultDone(t, c, id, "jyo")
	if err := actions.CreateSocialAccount(c.Context(), "jyo", "instagram", "akun_lama"); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`UPDATE giveaways SET results_url='https://example.test/legacy',winner_details='@pemenang_lama'`,
		`INSERT INTO giveaway_account_tasks(account_id,giveaway_id,completed_at) VALUES(1,1,12345)`,
		`UPDATE social_accounts SET archived_at=12345`,
		`INSERT INTO account_task_exclusions(account_id,task_effort) VALUES(1,'story')`,
		`INSERT INTO labels(name,name_key) VALUES('Label lama','label lama')`,
		`INSERT INTO giveaway_labels(giveaway_id,label_id) VALUES(1,1)`,
		`DROP TABLE giveaway_results`, // Isolated in-memory fixture, never a persistent database.
	} {
		if _, err := db.Exec(c.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	before, err := actions.Find(c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations.All {
		if m.Name == "0001_01_01_000013_create_giveaway_results" {
			if err := m.Run(c.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	after, err := actions.Find(c.Context(), id)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("migration rewrote existing giveaway", err)
	}
	for _, query := range []string{
		`SELECT count(*) FROM giveaway_tasks WHERE member='jyo' AND completed_at IS NOT NULL`,
		`SELECT count(*) FROM giveaway_account_tasks WHERE completed_at=12345`,
		`SELECT count(*) FROM social_accounts WHERE handle='akun_lama' AND archived_at=12345`,
		`SELECT count(*) FROM account_task_exclusions WHERE task_effort='story'`,
		`SELECT count(*) FROM giveaway_labels WHERE giveaway_id=1 AND label_id=1`,
	} {
		n, err := db.SelectOne[int](c.Context(), query)
		if err != nil || n != 1 {
			t.Fatal("migration changed history/settings", query, n, err)
		}
	}
	login(t, c)
	c.Get("/hasil").AssertOK().AssertSee("Data sebelum migrasi").AssertSee("Sudah ada catatan hasil di katalog")
	c.Get("/giveaways/1/results").AssertOK().AssertSee("@pemenang_lama").AssertSee("https://example.test/legacy").AssertSee("@akun_lama")
}
