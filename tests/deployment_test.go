package tests

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/ditrois/giveaway/bootstrap"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestDeploymentLockIncludesSessionWritesAndLeavesBareHealthAvailable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "publication.lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	c := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "database", "CACHE_STORE": "database",
		"QUEUE_CONNECTION": "sync", "OTEL_SDK_DISABLED": "true", workspace.PasswordKey: testPassword, "GIVEAWAY_WRITER_LOCK": path,
	}), laraveltest.RefreshDatabase)
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	c.Get("/login").AssertStatus(503).AssertHeader("Retry-After", "5")
	c.Get("/up").AssertOK().AssertSee("Sistem aktif")
	c.Get("/assets/app.css").AssertOK()
	c.Get("/.well-known/giveaway-release").AssertOK().AssertSee(workspace.WriterProtocol)
	count, err := db.Table("sessions").Count(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("locked request created %d sessions", count)
	}
	syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	c.Get("/login").AssertOK()
	hold := filepath.Join(filepath.Dir(path), "deployment-maintenance.json")
	if err := os.WriteFile(hold, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	c.Get("/tasks").AssertStatus(503)
	os.Remove(hold)
	os.Remove(path)
	c.Get("/login").AssertStatus(503)
}
