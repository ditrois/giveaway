package tasks

import (
	"errors"
	"net/http"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/web"
)

type Page struct {
	Name          string
	Pending, Done []actions.Task
	Problem       string
}

func Index(r *web.Request) *web.Response { return render(r, "", http.StatusOK) }

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[struct {
		State     string `json:"state"`
		AccountID int64  `json:"account_id"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if form.AccountID < 0 || (form.State != "done" && form.State != "pending") {
		return web.Abort(http.StatusBadRequest)
	}
	err = actions.SetTaskDone(r, workspace.Current(r).ID, id, form.AccountID, form.State == "done")
	if errors.Is(err, actions.ErrInactiveGiveaway) {
		return render(r, err.Error(), http.StatusConflict)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/tasks").WithStatus(http.StatusSeeOther)
}

func render(r *web.Request, problem string, status int) *web.Response {
	member := workspace.Current(r)
	list, err := actions.ActiveTasks(r, member.ID)
	if err != nil {
		return web.Fail(err)
	}
	p := Page{Name: member.Name, Problem: problem}
	for _, task := range list {
		if task.Done() {
			p.Done = append(p.Done, task)
		} else {
			p.Pending = append(p.Pending, task)
		}
	}
	return web.View("tasks", p).WithStatus(status)
}
