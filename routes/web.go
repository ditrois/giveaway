package routes

import (
	"github.com/ditrois/giveaway/handlers/giveaways"
	"github.com/ditrois/giveaway/handlers/sessions"
	"github.com/ditrois/giveaway/handlers/taxonomy"
	"github.com/ditrois/giveaway/resources"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Assets(route *routing.Router, _ *config.Config) {
	route.Get("/assets/app.css", func(*web.Request) *web.Response {
		return web.Text(resources.CSS).WithHeader("Content-Type", "text/css; charset=utf-8").WithHeader("Cache-Control", "public, max-age=3600")
	})
}

func Web(route *routing.Router, _ *config.Config) {
	guest := route.Middleware(auth.RedirectIfAuthenticated{})
	guest.Get("/login", sessions.Create).Name("login")
	guest.Post("/login", sessions.Store).Middleware(middleware.ThrottlePerMinute(8).WithBucket("login"))
	team := route.Middleware(auth.Authenticate{})
	team.Get("/", giveaways.Index).Name("dashboard")
	team.Get("/giveaways/new", giveaways.Create)
	team.Post("/giveaways", giveaways.Store)
	team.Get("/giveaways/{giveaway}", giveaways.Show)
	team.Get("/giveaways/{giveaway}/edit", giveaways.Edit)
	team.Post("/giveaways/{giveaway}", giveaways.Update)
	team.Get("/taxonomy", taxonomy.Index)
	team.Post("/taxonomy/{kind}", taxonomy.Store)
	team.Post("/taxonomy/{kind}/{taxon}", taxonomy.Update)
	team.Post("/logout", sessions.Destroy)
}
