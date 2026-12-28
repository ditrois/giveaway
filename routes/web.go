package routes

import (
	"github.com/ditrois/giveaway/handlers/accounts"
	"github.com/ditrois/giveaway/handlers/giveaways"
	"github.com/ditrois/giveaway/handlers/inbox"
	"github.com/ditrois/giveaway/handlers/results"
	"github.com/ditrois/giveaway/handlers/sessions"
	"github.com/ditrois/giveaway/handlers/tasks"
	"github.com/ditrois/giveaway/handlers/taxonomy"
	"github.com/ditrois/giveaway/resources"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Assets(route *routing.Router, _ *config.Config) {
	route.Get("/assets/tasks.js", func(*web.Request) *web.Response {
		return web.Text(resources.TasksJS).WithHeader("Content-Type", "text/javascript; charset=utf-8")
	})
	route.Get("/.well-known/giveaway-release", workspace.ReleaseIdentity)
	route.Get("/up", func(*web.Request) *web.Response { return web.Text("Sistem aktif") })
	route.Get("/assets/app.css", func(*web.Request) *web.Response {
		return web.Text(resources.CSS).WithHeader("Content-Type", "text/css; charset=utf-8").WithHeader("Cache-Control", "public, max-age=3600")
	})
}

func Web(route *routing.Router, _ *config.Config) {
	guest := route.Middleware(web.MiddlewareFunc(workspace.GuestsOnly))
	guest.Get("/login", sessions.Create).Name("login")
	guest.Post("/login", sessions.Store).Middleware(middleware.ThrottlePerMinute(8).WithBucket("login"))
	team := route.Middleware(web.MiddlewareFunc(workspace.RequireMember))
	team.Get("/", giveaways.Index).Name("dashboard")
	team.Get("/tasks", tasks.Index)
	team.Get("/hasil", results.Index)
	team.Get("/giveaways/{giveaway}/results", results.Edit)
	team.Post("/giveaways/{giveaway}/results", results.Store)
	team.Get("/tautan", inbox.Index)
	team.Post("/tautan", inbox.Store)
	team.Post("/tasks/{giveaway}", tasks.Update)
	team.Get("/settings/accounts", accounts.Index)
	team.Post("/settings/accounts", accounts.Store)
	team.Post("/settings/accounts/{account}", accounts.Update)
	manager := team.Middleware(web.MiddlewareFunc(workspace.RequireJyo))
	manager.Get("/giveaways/trash", giveaways.Trash)
	manager.Get("/giveaways/{giveaway}/delete", giveaways.ConfirmDelete)
	manager.Post("/giveaways/{giveaway}/delete", giveaways.Delete)
	manager.Post("/giveaways/{giveaway}/restore", giveaways.Restore)
	manager.Post("/giveaways/{giveaway}/classify", giveaways.Classify)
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
