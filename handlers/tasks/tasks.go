package tasks

import (
	"errors"
	"fmt"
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
	Tabs                    []Tab
	RegionTabs              []Tab
	Filtered                bool
	CanManage               bool
}

type Group struct {
	Name  string
	Tasks []TaskCard
}

type TaskCard struct {
	actions.Task
	Action                 string
	CanManage              bool
	TaskEfforts            []models.Option
	Categories             []models.Taxon
	PrizeCategoryID        int64
	ClassifyURL, DeleteURL string
}

type Tab struct {
	Name, URL string
	Selected  bool
	Count     int
}

const (
	defaultFilter   = "basic"
	allFilter       = "all"
	ungroupedFilter = "ungrouped"
)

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
	return web.Redirect("/tasks" + models.ParseTaskFilters(r.URL.Query()).Query()).WithStatus(http.StatusSeeOther)
}

func render(r *web.Request, problem string, status int) *web.Response {
	member := workspace.Current(r)
	list, err := actions.ActiveTasks(r, member.ID)
	if err != nil {
		return web.Fail(err)
	}
	filters := models.ParseTaskFilters(r.URL.Query())
	filter := filters.Effort
	var taxa actions.Taxonomy
	if member.CanManageGiveaways() {
		taxa, err = actions.Taxa(r)
		if err != nil {
			return web.Fail(err)
		}
	}
	urlFor := func(effort, region string) string {
		return "/tasks" + (models.TaskFilters{Effort: effort, Region: region}).Query()
	}
	regionCounts := make(map[string]int)
	regionTotal := 0
	for _, task := range list {
		if filter == allFilter || filter == filterKey(task.TaskEffort) {
			regionCounts[models.TaskRegion(task.Region)]++
			regionTotal++
		}
	}
	effortTotal := 0
	for _, task := range list {
		if filters.Region == "all" || models.TaskRegion(task.Region) == filters.Region {
			effortTotal++
		}
	}
	p := Page{CanManage: member.CanManageGiveaways(), Name: member.Name, Problem: problem, Filtered: filter != allFilter || filters.Region != "all",
		Tabs:       []Tab{{Name: "Semua", URL: urlFor(allFilter, filters.Region), Selected: filter == allFilter, Count: effortTotal}},
		RegionTabs: []Tab{{Name: "Semua wilayah", URL: urlFor(filter, "all"), Selected: filters.Region == "all", Count: regionTotal}}}
	for _, region := range []struct{ key, name string }{{"indonesia", "Indonesia"}, {"international", "Non-Indonesia / Worldwide"}, {"unknown", "Wilayah belum jelas"}} {
		p.RegionTabs = append(p.RegionTabs, Tab{Name: region.name, URL: urlFor(filter, region.key), Selected: filters.Region == region.key, Count: regionCounts[region.key]})
	}
	counts := make(map[string]int)
	pending, done := make(map[string][]TaskCard), make(map[string][]TaskCard)
	for _, task := range list {
		if filters.Region != "all" && models.TaskRegion(task.Region) != filters.Region {
			continue
		}
		counts[task.TaskEffort]++
		if filter != allFilter && filter != filterKey(task.TaskEffort) {
			continue
		}
		card := TaskCard{Task: task, Action: fmt.Sprintf("/tasks/%d%s", task.ID, filters.Query())}
		if member.CanManageGiveaways() {
			card.CanManage = true
			card.TaskEfforts, card.Categories = models.TaskEfforts(), taxa.Categories
			if task.CategoryID != nil {
				card.PrizeCategoryID = *task.CategoryID
			}
			card.ClassifyURL = fmt.Sprintf("/giveaways/%d/classify%s", task.ID, filters.Query())
			card.DeleteURL = fmt.Sprintf("/giveaways/%d/delete%s", task.ID, filters.Query())
		}
		if task.Done() {
			done[task.TaskEffort] = append(done[task.TaskEffort], card)
			p.DoneCount++
		} else {
			pending[task.TaskEffort] = append(pending[task.TaskEffort], card)
			p.PendingCount++
		}
	}
	for _, effort := range models.TaskEfforts() {
		key := filterKey(effort.Value)
		p.Tabs = append(p.Tabs, Tab{Name: effort.Name, URL: urlFor(key, filters.Region), Selected: key == filter, Count: counts[effort.Value]})
		if list := pending[effort.Value]; len(list) > 0 {
			p.Pending = append(p.Pending, Group{Name: effort.Name, Tasks: list})
		}
		if list := done[effort.Value]; len(list) > 0 {
			p.Done = append(p.Done, Group{Name: effort.Name, Tasks: list})
		}
	}
	return web.View("tasks", p).WithStatus(status)
}

func effortFilter(r *web.Request) string {
	filter := r.URL.Query().Get("effort")
	if filter == allFilter || filter == ungroupedFilter || (filter != "" && actions.HasOption(models.TaskEfforts(), filter)) {
		return filter
	}
	return defaultFilter
}

func filterKey(effort string) string {
	if effort == "" {
		return ungroupedFilter
	}
	return effort
}

func filterURL(filter string) string {
	return "/tasks" + filterQuery(filter)
}

func filterQuery(filter string) string {
	return "?effort=" + filter
}
