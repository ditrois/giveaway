package sessions

import (
	"net/http"

	"github.com/ditrois/giveaway/workspace"
	laravel "go.laravel.com"
	"go.laravel.com/web"
)

type Login struct {
	Member   string `json:"member"`
	Password string `json:"password"`
}

type Page struct {
	Members  []workspace.Member
	Selected string
	Problem  string
}

func Create(*web.Request) *web.Response { return web.View("login", Page{Members: workspace.Members()}) }

func Store(r *web.Request) *web.Response {
	form, err := r.Bind[Login]()
	if err != nil {
		return web.Fail(err)
	}
	member := workspace.Lookup(form.Member)
	access := laravel.ServicesOf[*workspace.Access](r)
	if member.ID == "" || !access.Matches(form.Password) {
		return web.View("login", Page{Members: workspace.Members(), Selected: member.ID, Problem: "Pilih nama Anda dan pastikan kata sandi bersama sudah benar."}).WithStatus(http.StatusUnprocessableEntity)
	}
	workspace.SignIn(r, member)
	return web.Redirect("/tasks").WithStatus(http.StatusSeeOther)
}

func Destroy(r *web.Request) *web.Response {
	r.Session().Invalidate()
	return web.Redirect("/login").WithStatus(http.StatusSeeOther)
}
