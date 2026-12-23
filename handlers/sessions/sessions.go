package sessions

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)), rule.Field(&f.Password, rule.Required, rule.Max(72)))
}

func Create(*web.Request) *web.Response { return web.View("login", nil) }

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}
	if len(form.Password) > 72 {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	if err := auth.Attempt(r, form.Email, form.Password, false); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/").WithStatus(http.StatusSeeOther)
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/login").WithStatus(http.StatusSeeOther)
}
