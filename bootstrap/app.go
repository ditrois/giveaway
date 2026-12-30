package bootstrap

import (
	"time"

	"github.com/ditrois/giveaway/database/migrations"
	"github.com/ditrois/giveaway/database/seeders"
	"github.com/ditrois/giveaway/resources"
	"github.com/ditrois/giveaway/routes"
	"github.com/ditrois/giveaway/workspace"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/middleware"
	"go.laravel.com/web"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{Bare: routes.Assets, Web: routes.Web},
		Views:  resources.Views, Drivers: []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Seeders:    seeders.All,
		Errors:     web.Errors{Render: renderError},
		Register:   workspace.ValidateConfiguration,
		Services:   laravel.BuildServices(workspace.NewAccess),
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Database.Init = []string{"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON"}
			// Keep the database expiry and persistent browser cookie in sync, even
			// when an older environment still specifies the former two-hour limit.
			cfg.Session.Lifetime = 365 * 24 * time.Hour
			cfg.Session.ExpireOnClose = false
			if cfg.App.Env == config.Production {
				cfg.App.Debug = false
				cfg.Session.Secure = config.SecureAlways
			}
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Global.Prepend(web.MiddlewareFunc(workspace.CoordinateWriters))
			m.Global.Append(web.MiddlewareFunc(securityHeaders))
			m.Web.Prepend(web.MiddlewareFunc(privateResponse))
			m.Replace(middleware.TrimStrings{Except: []string{"password"}})
		},
	}
}

func privateResponse(r *web.Request, next web.Next) *web.Response {
	return next(r).WithHeader("Cache-Control", "private, no-store")
}

func securityHeaders(r *web.Request, next web.Next) *web.Response {
	return next(r).
		WithHeader("X-Giveaway-Release", workspace.BuildCommit).
		WithHeader("Content-Language", "id").
		WithHeader("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'").
		WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("X-Robots-Tag", "noindex, nofollow")
}
