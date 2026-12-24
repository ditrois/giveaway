package accounts

import (
	"errors"
	"net/http"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/web"
)

type Page struct {
	Platforms, TaskEfforts          []models.Option
	Active, Archived                []models.SocialAccount
	Name, Problem, Platform, Handle string
	ActivePages, ArchivedPages      models.Pagination
}

type Input struct {
	Platform        string   `json:"platform"`
	Handle          string   `json:"handle"`
	Action          string   `json:"action"`
	ExcludedEfforts []string `json:"excluded_efforts"`
}

func Index(r *web.Request) *web.Response { return render(r, Input{}, "", http.StatusOK) }

func Store(r *web.Request) *web.Response {
	input, err := r.Bind[Input]()
	if err != nil {
		return web.Fail(err)
	}
	err = actions.CreateSocialAccount(r, workspace.Current(r).ID, input.Platform, input.Handle)
	return saved(r, input, err)
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("account")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Bind[Input]()
	if err != nil {
		return web.Fail(err)
	}
	member := workspace.Current(r).ID
	switch input.Action {
	case "rename":
		err = actions.RenameSocialAccount(r, member, id, input.Handle)
	case "exclusions":
		for i, effort := range input.ExcludedEfforts {
			if effort == "ungrouped" {
				input.ExcludedEfforts[i] = ""
			}
		}
		err = actions.SetAccountTaskExclusions(r, member, id, input.ExcludedEfforts)
	case "archive", "restore":
		err = actions.SetSocialAccountArchived(r, member, id, input.Action == "archive")
	default:
		return web.Abort(http.StatusBadRequest)
	}
	return saved(r, Input{}, err)
}

func saved(r *web.Request, input Input, err error) *web.Response {
	switch {
	case err == nil:
		return web.Redirect("/settings/accounts").WithStatus(http.StatusSeeOther)
	case errors.Is(err, actions.ErrAccountNotFound):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, actions.ErrAccountPlatform), errors.Is(err, actions.ErrAccountHandle), errors.Is(err, actions.ErrAccountDuplicate), errors.Is(err, actions.ErrAccountEffort):
		return render(r, input, err.Error(), http.StatusUnprocessableEntity)
	default:
		return web.Fail(err)
	}
}

func render(r *web.Request, input Input, problem string, status int) *web.Response {
	member := workspace.Current(r)
	list, err := actions.SocialAccounts(r, member.ID)
	if err != nil {
		return web.Fail(err)
	}
	p := Page{Name: member.Name, Platforms: models.SocialPlatforms(), TaskEfforts: models.TaskEfforts(), Problem: problem, Platform: input.Platform, Handle: input.Handle}
	for _, account := range list {
		if account.ArchivedAt == nil {
			p.Active = append(p.Active, account)
		} else {
			p.Archived = append(p.Archived, account)
		}
	}
	q := r.URL.Query()
	models.SetPage(q, "page", models.ClampPage(models.PageNumber(q, "page"), len(p.Active)))
	models.SetPage(q, "arsip", models.ClampPage(models.PageNumber(q, "arsip"), len(p.Archived)))
	p.ActivePages = models.NewPagination("Halaman akun aktif", models.PageNumber(q, "page"), len(p.Active), func(n int) string {
		return models.PageURL("/settings/accounts", q, "page", n)
	})
	p.ArchivedPages = models.NewPagination("Halaman akun diarsipkan", models.PageNumber(q, "arsip"), len(p.Archived), func(n int) string {
		return models.PageURL("/settings/accounts", q, "arsip", n)
	})
	p.Active = models.PageItems(p.Active, p.ActivePages)
	p.Archived = models.PageItems(p.Archived, p.ArchivedPages)
	return web.View("accounts", p).WithStatus(status)
}
