package tasks

import (
	"errors"
	"net/http"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/web"
)

type Page struct {
	Name, Problem           string
	Pending, Done           []Group
	PendingCount, DoneCount int
}

type Group struct {
	Name  string
	Tasks []actions.Task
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
	pending, done := make(map[string][]actions.Task), make(map[string][]actions.Task)
	for _, task := range list {
		if task.Done() {
			done[task.TaskEffort] = append(done[task.TaskEffort], task)
			p.DoneCount++
		} else {
			pending[task.TaskEffort] = append(pending[task.TaskEffort], task)
			p.PendingCount++
		}
	}
	for _, effort := range models.TaskEfforts() {
		if list := pending[effort.Value]; len(list) > 0 {
			p.Pending = append(p.Pending, Group{Name: effort.Name, Tasks: list})
		}
		if list := done[effort.Value]; len(list) > 0 {
			p.Done = append(p.Done, Group{Name: effort.Name, Tasks: list})
		}
	}
	return web.View("tasks", p).WithStatus(status)
}
