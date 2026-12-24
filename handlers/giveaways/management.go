package giveaways

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/web"
)

type DeletePage struct {
	Giveaway  models.Giveaway
	ReturnURL string
	DeleteURL string
}

type TrashPage struct {
	Rows  []models.Giveaway
	Pages models.Pagination
}

func ConfirmDelete(r *web.Request) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	g, err := actions.Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("delete-giveaway", DeletePage{Giveaway: g, ReturnURL: taskReturnURL(r), DeleteURL: fmt.Sprintf("/giveaways/%d/delete%s", id, strings.TrimPrefix(taskReturnURL(r), "/tasks"))})
}

func Delete(r *web.Request) *web.Response  { return changeDeleted(r, false) }
func Restore(r *web.Request) *web.Response { return changeDeleted(r, true) }

func changeDeleted(r *web.Request, restore bool) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Bind[struct {
		Revision int64 `json:"revision"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if id < 1 || input.Revision < 1 {
		return web.Abort(http.StatusBadRequest)
	}
	if restore {
		err = actions.RestoreGiveaway(r, id, input.Revision)
	} else {
		err = actions.SoftDeleteGiveaway(r, id, input.Revision)
	}
	if err != nil {
		return managementError(err)
	}
	if restore {
		return web.Redirect(models.PageURL("/giveaways/trash", nil, "page", models.PageNumber(r.URL.Query(), "page"))).WithStatus(http.StatusSeeOther)
	}
	return web.Redirect(taskReturnURL(r)).WithStatus(http.StatusSeeOther)
}

func Classify(r *web.Request) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Bind[struct {
		Revision   int64  `json:"revision"`
		TaskEffort string `json:"task_effort"`
		Category   string `json:"category"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if id < 1 || input.Revision < 1 || !actions.HasOption(models.TaskEfforts(), input.TaskEffort) {
		return web.Abort(http.StatusBadRequest)
	}
	var category *int64
	if input.Category != "" {
		n, err := strconv.ParseInt(input.Category, 10, 64)
		if err != nil || n < 1 {
			return web.Abort(http.StatusBadRequest)
		}
		category = &n
	}
	if err := actions.ClassifyGiveaway(r, id, input.Revision, input.TaskEffort, category); err != nil {
		return managementError(err)
	}
	return web.Redirect(taskReturnURL(r)).WithStatus(http.StatusSeeOther)
}

func Trash(r *web.Request) *web.Response {
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100000 {
			return web.Abort(http.StatusBadRequest)
		}
		page = n
	}
	rows, total, err := actions.ListDeletedGiveaways(r, page)
	if err != nil {
		return web.Fail(err)
	}
	p := TrashPage{Rows: rows, Pages: models.NewPagination("Halaman sampah", page, total, func(n int) string {
		return models.PageURL("/giveaways/trash", nil, "page", n)
	})}
	return web.View("trash", p)
}

func taskReturnURL(r *web.Request) string {
	filters, _ := url.ParseQuery(models.ParseTaskFilters(r.URL.Query()).Query()[1:])
	for _, key := range []string{"page", "selesai"} {
		models.SetPage(filters, key, models.PageNumber(r.URL.Query(), key))
	}
	return "/tasks?" + filters.Encode()
}

func managementError(err error) *web.Response {
	status := http.StatusConflict
	if errors.Is(err, actions.ErrTaxonomy) {
		status = http.StatusUnprocessableEntity
	} else if !errors.Is(err, actions.ErrStale) {
		return web.Fail(err)
	}
	return web.View("management-error", struct{ Problem string }{err.Error()}).WithStatus(status)
}
