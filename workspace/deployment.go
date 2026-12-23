package workspace

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"syscall"

	laravel "go.laravel.com"
	"go.laravel.com/web"
)

// BuildCommit is set only by the reviewed release build.
var BuildCommit = "development"

const WriterProtocol = "giveaway-activation-writers-v1"

func openWriterLock(path string) (*os.File, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("absolute writer lock required")
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	opened, err := file.Stat()
	current, currentErr := os.Lstat(path)
	if err != nil || currentErr != nil || !opened.Mode().IsRegular() || opened.Mode().Perm()&0022 != 0 || !os.SameFile(opened, current) {
		file.Close()
		return nil, errors.New("unsafe writer lock")
	}
	stat, ok := opened.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		file.Close()
		return nil, errors.New("untrusted writer lock owner")
	}
	return file, nil
}

func CoordinateWriters(r *web.Request, next web.Next) *web.Response {
	access := laravel.ServicesOf[*Access](r)
	// These bare routes never initialize a session, cache, or database operation.
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && (r.URL.Path == "/up" || r.URL.Path == "/assets/app.css" || r.URL.Path == "/.well-known/giveaway-release") {
		return next(r)
	}
	if access.writerLock == "" && !access.production {
		return next(r)
	}
	unavailable := func() *web.Response {
		return web.Text("Pembaruan sistem sedang berlangsung. Silakan coba lagi.").WithStatus(http.StatusServiceUnavailable).WithHeader("Retry-After", "5").WithHeader("Cache-Control", "private, no-store")
	}
	file, err := openWriterLock(access.writerLock)
	if err != nil {
		return unavailable()
	}
	defer file.Close()
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return unavailable()
	}
	// Validate the inode again after acquiring, and never pass through a stale maintenance hold.
	current, err := os.Lstat(access.writerLock)
	opened, statErr := file.Stat()
	if err != nil || statErr != nil || !os.SameFile(current, opened) {
		return unavailable()
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(access.writerLock), "deployment-maintenance.json")); !os.IsNotExist(err) {
		return unavailable()
	}
	return next(r) // The global middleware encloses StartSession's database save as well.
}

func ReleaseIdentity(r *web.Request) *web.Response {
	access := laravel.ServicesOf[*Access](r)
	coordinated := false
	if file, err := openWriterLock(access.writerLock); err == nil {
		coordinated = true
		file.Close()
	}
	return web.JSON(map[string]any{"commit": BuildCommit, "writer_protocol": WriterProtocol, "coordinated": coordinated}).WithHeader("Cache-Control", "private, no-store")
}
