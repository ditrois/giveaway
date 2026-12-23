package bootstrap

import (
	"github.com/ditrois/giveaway/commands"
	"github.com/ditrois/giveaway/database/migrations"
	"github.com/ditrois/giveaway/database/seeders"
	"github.com/ditrois/giveaway/models"
	"github.com/ditrois/giveaway/resources"
	"github.com/ditrois/giveaway/routes"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/middleware"
	"go.laravel.com/web"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{Bare: routes.Assets, Web: routes.Web, Health: "/up"},
		Views:  resources.Views, Drivers: []db.Driver{sqlite.Driver},
		Migrations: migrations.All, Commands: []laravel.Command{&commands.CreateUser{}},
		Seeders: seeders.All,
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Database.Init = []string{"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON"}
			if cfg.App.Env == config.Production {
				cfg.App.Debug = false
				cfg.Session.Secure = config.SecureAlways
			}
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Global.Append(web.MiddlewareFunc(securityHeaders))
			m.Web.Prepend(web.MiddlewareFunc(privateResponse))
			m.Web.Append(auth.Session[models.User]{})
			m.Replace(middleware.TrimStrings{Except: []string{"password"}})
		},
	}
}

func privateResponse(r *web.Request, next web.Next) *web.Response {
	return next(r).WithHeader("Cache-Control", "private, no-store")
}

func securityHeaders(r *web.Request, next web.Next) *web.Response {
	return next(r).
		WithHeader("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'").
		WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("X-Robots-Tag", "noindex, nofollow")
}
