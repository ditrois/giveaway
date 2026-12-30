package tests

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/ditrois/giveaway/bootstrap"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func yearSessionEnv(database string) laraveltest.Option {
	return laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "APP_DEBUG": "false", "SESSION_DRIVER": "database", "CACHE_STORE": "database",
		"DATABASE_URL": database, "QUEUE_CONNECTION": "sync", "OTEL_SDK_DISABLED": "true",
		"SESSION_COOKIE": "giveaway_session", "SESSION_LIFETIME": "120", "SESSION_EXPIRE_ON_CLOSE": "true",
		workspace.PasswordKey: testPassword,
	})
}

func TestPersistentLoginForEveryMemberRenewsAndLogoutRevokesIt(t *testing.T) {
	for _, member := range workspace.Members() {
		t.Run(member.ID, func(t *testing.T) {
			c := laraveltest.New(t, bootstrap.Options(), yearSessionEnv("sqlite::memory:"), laraveltest.RefreshDatabase)
			c.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
			loginAs(t, c, member.ID, member.Name)
			page := c.Get("/tasks").AssertOK().AssertSee(member.Name + ", program berikut")
			cookie := page.Cookie("giveaway_session")
			if cookie == nil || cookie.MaxAge != 365*24*60*60 || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
				t.Fatal("login must set a persistent one-year HttpOnly, SameSite=Lax cookie")
			}
			// These requests use only the original login cookie, never ActingAs/WithSession.
			c.Travel(364 * 24 * time.Hour).Get("/tasks").AssertOK().AssertSee(member.Name + ", program berikut")
			page = c.Travel(364 * 24 * time.Hour).Get("/tasks").AssertOK()
			oldSession := page.Cookie("giveaway_session").Value
			c.Post("/logout", nil).AssertRedirect("/login")
			c.Get("/tasks").AssertRedirect("/login")
			count, err := db.Table("sessions").Where("id", "=", oldSession).Count(c.Context())
			if err != nil || count != 0 {
				t.Fatal("sign-out must revoke the previously authenticated database session")
			}
		})
	}
}

func TestLoginExpiresAfterMoreThanOneYearWithoutActivity(t *testing.T) {
	c := laraveltest.New(t, bootstrap.Options(), yearSessionEnv("sqlite::memory:"), laraveltest.RefreshDatabase)
	c.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	login(t, c)
	c.Travel(365*24*time.Hour + time.Second).Get("/tasks").AssertRedirect("/login")
}

func TestPersistentLoginSurvivesNewAppInstanceWithSameSQLiteAndKey(t *testing.T) {
	key := crypt.GenerateKey(crypt.AES256CBC)
	env := yearSessionEnv("sqlite:" + filepath.Join(t.TempDir(), "sessions.sqlite"))
	sharedKey := laraveltest.Env(map[string]string{"APP_KEY": key})
	first := laraveltest.New(t, bootstrap.Options(), env, sharedKey)
	first.Command("migrate").AssertSuccessful()
	login(t, first)
	page := first.Get("/tasks").AssertOK()
	cookies := (&http.Response{Header: page.Header}).Cookies()
	var saved *http.Cookie
	for _, cookie := range cookies {
		if cookie.Name == "giveaway_session" {
			saved = cookie
		}
	}
	if saved == nil {
		t.Fatal("missing persistent browser cookie")
	}
	// A fresh instance and cookie jar models returning after closing the browser
	// or restarting the app. Only the persistent cookie, key and SQLite are reused.
	second := laraveltest.New(t, bootstrap.Options(), env, sharedKey)
	request, err := http.NewRequest(http.MethodGet, "http://localhost/tasks", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(saved)
	second.Do(request).AssertOK().AssertSee("Jyo, program berikut")
}
