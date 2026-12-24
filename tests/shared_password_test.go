package tests

import (
	"net/url"
	"regexp"
	"testing"

	"github.com/ditrois/giveaway/bootstrap"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/laraveltest"
)

func TestEightByteConfiguredPasswordWorksForAllMembersAndRejectsOtherPasswords(t *testing.T) {
	const configured = "Key9!abc"
	c := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "APP_DEBUG": "false", "SESSION_DRIVER": "database", "CACHE_STORE": "database",
		"DATABASE_URL": "sqlite::memory:", "QUEUE_CONNECTION": "sync", "OTEL_SDK_DISABLED": "true", workspace.PasswordKey: configured,
	}), laraveltest.RefreshDatabase)
	token := regexp.MustCompile(`name="_token" value="([^"]+)"`)
	for _, member := range workspace.Members() {
		page := c.Get("/login").AssertOK()
		match := token.FindStringSubmatch(page.Body)
		if len(match) != 2 {
			t.Fatal("missing CSRF token")
		}
		c.Post("/login", url.Values{"member": {member.ID}, "password": {configured}, "_token": {match[1]}}).AssertRedirect("/tasks").AssertSee(member.Name + ", program berikut")
		c.Post("/logout", nil).AssertRedirect("/login")
	}
	for _, rejected := range []string{"previous-password-fixture", "incorrect-fixture"} {
		page := c.Get("/login").AssertOK()
		match := token.FindStringSubmatch(page.Body)
		if len(match) != 2 {
			t.Fatal("missing CSRF token")
		}
		c.Post("/login", url.Values{"member": {"jyo"}, "password": {rejected}, "_token": {match[1]}}).AssertUnprocessable()
		c.Get("/tasks").AssertRedirect("/login")
	}
}
