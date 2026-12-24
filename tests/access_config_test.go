package tests

import (
	"strings"
	"testing"

	"github.com/ditrois/giveaway/bootstrap"
	"github.com/ditrois/giveaway/workspace"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

func TestSharedPasswordConfigurationLimits(t *testing.T) {
	for _, test := range []struct {
		env, host, password string
		allowed             bool
	}{
		{"local", "127.0.0.1", "password", true}, {"local", "::1", "password", true},
		{"local", "0.0.0.0", "password", false}, {"production", "127.0.0.1", "password", false},
		{"production", "127.0.0.1", "", false}, {"production", "127.0.0.1", "example-strong-fixture", true},
		{"production", "127.0.0.1", "Key9!abc", true},
		{"production", "127.0.0.1", "Short9!", false},
		{"production", "127.0.0.1", "PASSWORD", false},
		{"production", "127.0.0.1", strings.Repeat("x", 256), true},
		{"production", "127.0.0.1", strings.Repeat("x", 257), false},
	} {
		options := bootstrap.Options()
		options.Env = config.NewEnv(map[string]string{"APP_ENV": test.env, "SERVER_HOST": test.host, workspace.PasswordKey: test.password})
		_, err := laravel.Migrations(options)
		if test.allowed && err != nil {
			t.Fatalf("unexpected rejection of %s on %s: %v", test.env, test.host, err)
		}
		if !test.allowed && (err == nil || !strings.Contains(err.Error(), workspace.PasswordKey)) {
			t.Fatalf("expected password rejection for %s on %s: %v", test.env, test.host, err)
		}
	}
}
