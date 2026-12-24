package workspace

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/view"
	"go.laravel.com/web"
)

const PasswordKey = "GIVEAWAY_SHARED_PASSWORD"
const memberKey = "giveaway.member"

type Member struct{ ID, Name string }

func (m Member) CanManageGiveaways() bool { return m.ID == "jyo" }

func Members() []Member {
	return []Member{{"jyo", "Jyo"}, {"devi", "Devi"}, {"prema", "Prema"}, {"ersa", "Ersa"}}
}

func Lookup(id string) Member {
	for _, member := range Members() {
		if member.ID == id {
			return member
		}
	}
	return Member{}
}

type Access struct {
	digest     [sha256.Size]byte
	enabled    bool
	writerLock string
	production bool
}

func NewAccess(env *config.Env, app *laravel.App) Access {
	password := env.String(PasswordKey, "")
	return Access{digest: sha256.Sum256([]byte(password)), enabled: password != "", writerLock: env.String("GIVEAWAY_WRITER_LOCK", ""), production: app.Config().App.Env == config.Production}
}

func ValidateConfiguration(app *laravel.Registrar) error {
	cfg := app.Config()
	password := app.Env().String(PasswordKey, "")
	host := strings.Trim(cfg.Server.Host, "[]")
	loopback := host == "localhost" || net.ParseIP(host).IsLoopback()
	if len(password) >= 8 && len(password) <= 256 && !strings.EqualFold(password, "password") {
		return nil
	}
	if cfg.App.Env == config.Local && loopback && len(password) <= 256 {
		return nil
	}
	return errors.New("GIVEAWAY_SHARED_PASSWORD harus sepanjang 8–256 bita dan bukan kata sandi bawaan di luar pengembangan lokal pada alamat loopback")
}

func (a Access) Matches(password string) bool {
	if !a.enabled || len(password) == 0 || len(password) > 256 {
		return false
	}
	digest := sha256.Sum256([]byte(password))
	return subtle.ConstantTimeCompare(digest[:], a.digest[:]) == 1
}

func SignIn(r *web.Request, member Member) {
	r.Session().Invalidate()
	r.Session().Put(memberKey, member.ID)
}

func Current(r *web.Request) Member {
	if !r.HasSession() {
		return Member{}
	}
	id, _ := r.Session().Get(memberKey).(string)
	return Lookup(id)
}

func RequireMember(r *web.Request, next web.Next) *web.Response {
	member := Current(r)
	if member.ID == "" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return web.Abort(http.StatusUnauthorized)
		}
		return web.Redirect("/login")
	}
	return next(view.Share(r, "member", member))
}

func GuestsOnly(r *web.Request, next web.Next) *web.Response {
	if Current(r).ID != "" {
		return web.Redirect("/tasks").WithStatus(http.StatusSeeOther)
	}
	return next(r)
}

func RequireJyo(r *web.Request, next web.Next) *web.Response {
	if !Current(r).CanManageGiveaways() {
		return web.Abort(http.StatusForbidden)
	}
	return next(r)
}
