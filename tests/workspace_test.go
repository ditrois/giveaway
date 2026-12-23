package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/bootstrap"
	"github.com/ditrois/giveaway/models"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

const testPassword = "testing-only-password"

func newWorkspace(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "APP_DEBUG": "false", "SESSION_DRIVER": "database", "CACHE_STORE": "database",
		"DATABASE_URL": "sqlite::memory:", "QUEUE_CONNECTION": "sync", "BCRYPT_ROUNDS": "4", "OTEL_SDK_DISABLED": "true",
		workspace.PasswordKey: testPassword,
	}), laraveltest.RefreshDatabase)
}

func login(t *testing.T, c *laraveltest.Client) {
	t.Helper()
	loginAs(t, c, "jyo", "Jyo")
}

func loginAs(t *testing.T, c *laraveltest.Client, member, name string) {
	t.Helper()
	res := c.Get("/login").AssertOK().AssertSee("Ruang kerja privat")
	match := regexp.MustCompile(`name="_token" value="([^"]+)"`).FindStringSubmatch(res.Body)
	if len(match) != 2 {
		t.Fatal("login form has no CSRF token")
	}
	c.Post("/login", url.Values{"member": {member}, "password": {testPassword}, "_token": {match[1]}}).
		AssertRedirect("/tasks").AssertSee("Tugas saya").AssertSee(name + ", program berikut")
}

func TestWorkspaceRequiresLogin(t *testing.T) {
	c := newWorkspace(t)
	for _, path := range []string{"/", "/tasks", "/giveaways/new", "/giveaways/1", "/giveaways/1/edit", "/taxonomy"} {
		c.Get(path).AssertRedirect("/login")
	}
	c.Post("/giveaways", url.Values{"title": {"Guest draft"}}).AssertStatus(http.StatusUnauthorized)
	c.Post("/tasks/1", url.Values{"state": {"done"}}).AssertStatus(http.StatusUnauthorized)
	c.Get("/assets/app.css").AssertOK().AssertHeader("Content-Type", "text/css; charset=utf-8")
	login(t, c)
	c.Get("/").AssertOK().AssertHeader("Cache-Control", "private, no-store").AssertHeader("X-Robots-Tag", "noindex, nofollow")
	c.WithHeader("Sec-Fetch-Site", "cross-site").Post("/giveaways", url.Values{"title": {"Missing token"}}).AssertStatus(419)
	c.Get("/giveaways/928").AssertNotFound()
	c.Post("/logout", nil).AssertRedirect("/login")
	c.Get("/taxonomy").AssertRedirect("/login")
}

func TestPaginationKeepsFiltersAndDeadlineOrder(t *testing.T) {
	c := newWorkspace(t)
	c.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	login(t, c)
	for i := 0; i < actions.PageSize+1; i++ {
		deadline := time.Date(2030, 4, 5, 12, 0, 0, 0, time.UTC).Add(-time.Hour * time.Duration(i)).Unix()
		_, err := actions.Save(c.Context(), models.Giveaway{
			Title: fmt.Sprintf("Prize batch %02d", i), SourceURL: fmt.Sprintf("https://example.test/p/%d", i),
			Status: "open", Platform: "website", TimeZone: "UTC", DeadlineUnix: &deadline,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	c.Get("/?q=Prize+batch&status=open").AssertOK().AssertSeeInOrder("Prize batch 24", "Prize batch 01").AssertDontSee("Prize batch 00").
		AssertSeeHTML(`page=2&amp;q=Prize&#43;batch&amp;status=open`)
	c.Get("/?page=2&q=Prize+batch&status=open").AssertOK().AssertSee("Prize batch 00").AssertDontSee("Prize batch 01").AssertSee("Sebelumnya")
}

func TestCreateFilterEditAndArchive(t *testing.T) {
	c := newWorkspace(t)
	login(t, c)
	c.Post("/taxonomy/categories", url.Values{"name": {"Books"}}).AssertRedirect("/taxonomy").AssertSee("Books")
	c.Post("/taxonomy/labels", url.Values{"name": {"Local pickup"}}).AssertRedirect("/taxonomy").AssertSee("Local pickup")
	c.Post("/taxonomy/labels", url.Values{"name": {"Needs review"}}).AssertRedirect("/taxonomy")
	c.Post("/taxonomy/labels", url.Values{"name": {" local   Pickup "}}).AssertUnprocessable().AssertSee("sudah digunakan")
	taxa, err := actions.Taxa(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	var category string
	for _, item := range taxa.Categories {
		if item.Name == "Books" {
			category = strconv.FormatInt(item.ID, 10)
		}
	}
	first, second := strconv.FormatInt(taxa.Labels[0].ID, 10), strconv.FormatInt(taxa.Labels[1].ID, 10)
	form := url.Values{
		"title": {"Weekend draw 100%"}, "organizer": {"Example Shop"}, "source_url": {"https://instagram.com/p/Synthetic01?share=one"},
		"summary": {"<script>unsafe()</script>"}, "prizes": {"Book set\nStore voucher"}, "prize_value": {"IDR 200,000"}, "winner_count": {"2"},
		"status": {"open"}, "platform": {"instagram"}, "category": {category}, "labels[]": {first, second}, "region": {"Indonesia"},
		"eligibility": {"Residents only"}, "entry_steps": {"Follow the instructions on the post"}, "time_zone": {"Asia/Makassar"},
		"starts_at": {"2030-02-05T12:00"}, "ends_at": {"2030-02-20T19:15"}, "announced_at": {"2030-02-21T19:15"},
		"notes": {"Details verified by operator"}, "rules_url": {"https://example.test/rules"}, "results_url": {"https://example.test/results"},
		"winner_details": {"Results link saved for review"},
	}
	c.Get("/giveaways/new").AssertOK().AssertSee("Tambah program")
	c.Post("/giveaways", form).AssertRedirect("/giveaways/1").AssertSee("Weekend draw 100%").AssertSee("Local pickup").AssertSee("Needs review").
		AssertSee("https://www.instagram.com/p/Synthetic01/").AssertSee("20 Februari 2030 · 19:15").AssertSee("Details verified by operator").
		AssertSeeHTML("<dd>2</dd>").AssertDontSeeHTML("<script>unsafe()</script>")
	c.Get("/?q=100%25&status=open&platform=instagram&category=" + category + "&label=" + second).AssertOK().AssertSee("Weekend draw 100%")
	c.Get("/?q=100_").AssertOK().AssertSee("Tidak ada program yang cocok")
	c.Get("/?status=closed").AssertOK().AssertSee("Tidak ada program yang cocok")
	form.Set("source_url", "http://www.instagram.com/p/Synthetic01/?different=1#comment")
	c.Post("/giveaways", form).AssertUnprocessable().AssertSee("sudah digunakan pada program lain")
	form.Set("source_url", "https://www.instagram.com/p/Synthetic01/")
	c.Get("/giveaways/1/edit").AssertOK().AssertSee("Ubah program").AssertSee("2030-02-20T19:15")
	form.Set("revision", "1")
	form.Set("status", "archived")
	form.Set("title", "Archived draw")
	form["labels[]"] = []string{second}
	c.Post("/giveaways/1", form).AssertRedirect("/giveaways/1").AssertSee("Archived draw").AssertDontSee("Local pickup")
	form.Set("status", "open")
	c.Post("/giveaways/1", form).AssertStatus(http.StatusConflict).AssertSee("berubah saat Anda mengeditnya")
	c.Get("/").AssertOK().AssertDontSee("Archived draw")
	c.Get("/?status=archived").AssertOK().AssertSee("Archived draw")
	c.Post("/taxonomy/labels/"+second, url.Values{"name": {"Reviewed"}}).AssertRedirect("/taxonomy")
	c.Get("/giveaways/1").AssertOK().AssertSee("Reviewed")
}

func TestInvalidInputAndAtomicSave(t *testing.T) {
	c := newWorkspace(t)
	login(t, c)
	form := url.Values{"title": {"Test"}, "source_url": {"javascript:alert(1)"}, "platform": {"instagram"}, "status": {"open"},
		"starts_at": {"2030-05-01T16:00"}, "ends_at": {"2030-04-01T16:00"}, "time_zone": {"Asia/Jakarta"}}
	c.Post("/giveaways", form).AssertUnprocessable().AssertSee("HTTP atau HTTPS yang valid").AssertSee("Batas waktu tidak boleh mendahului waktu mulai")
	form.Set("source_url", "https://example.test/raffle")
	form.Del("ends_at")
	form.Set("category", "5000")
	c.Post("/giveaways", form).AssertUnprocessable().AssertSee("sudah tidak tersedia")
	form.Del("category")
	form.Set("labels[]", "5000")
	c.Post("/giveaways", form).AssertUnprocessable().AssertSee("sudah tidak tersedia")
	c.Get("/").AssertOK().AssertSee("Belum ada program hadiah")
}

func TestExampleSeedCanBeRepeated(t *testing.T) {
	c := newWorkspace(t)
	c.Seed("instagram-sources").Seed("instagram-sources")
	rows, err := db.Select[models.Giveaway](c.Context(), "SELECT * FROM giveaways ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("got %d examples; want four", len(rows))
	}
	for _, row := range rows {
		if row.Status != "draft" || row.Platform != "instagram" || row.Prizes != "" || row.Organizer != "" || row.EndsAt != "" {
			t.Fatalf("example contains unverified data: %#v", row)
		}
	}
}
