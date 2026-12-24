package tasks

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/web"
)

type Page struct {
	Name, Problem           string
	Pending, Done           []Group
	PendingCount, DoneCount int
	PendingPages, DonePages models.Pagination
	ResultsURL              string
	Tabs                    []Tab
	RegionTabs              []Tab
	MetricGroups            []FilterGroup
	Filtered                bool
	CanManage               bool
}

type FilterGroup struct {
	Name string
	Tabs []Tab
}

type Group struct {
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
	if wantsResults(r) {
		return render(r, "", http.StatusOK)
	}
	q := taskQuery(models.ParseTaskFilters(r.URL.Query()), models.PageNumber(r.URL.Query(), "page"), models.PageNumber(r.URL.Query(), "selesai"))
	return web.Redirect("/tasks?" + q.Encode()).WithStatus(http.StatusSeeOther)
}

func wantsResults(r *web.Request) bool { return r.Header.Get("X-Task-Results") == "1" }

func taskQuery(filters models.TaskFilters, pending, done int) url.Values {
	q, _ := url.ParseQuery(filters.Query()[1:])
	models.SetPage(q, "page", pending)
	models.SetPage(q, "selesai", done)
	return q
}

func render(r *web.Request, problem string, status int) *web.Response {
	member := workspace.Current(r)
	list, err := actions.ActiveTasks(r, member.ID)
	if err != nil {
		return web.Fail(err)
	}
	filters := models.ParseTaskFilters(r.URL.Query())

	var taxa actions.Taxonomy
	if member.CanManageGiveaways() {
		taxa, err = actions.Taxa(r)
		if err != nil {
			return web.Fail(err)
		}
	}
	// Faceted counts apply every selected filter except the current dimension.
	// Each giveaway is counted once, regardless of the member's social accounts.
	tabs := func(options []models.Option, dimension string) []Tab {
		var result []Tab
		for _, option := range options {
			candidate := filters
			switch dimension {
			case "effort":
				candidate.Effort = option.Value
			case "region":
				candidate.Region = option.Value
			case "prize":
				candidate.Prize = option.Value
			case "winners":
				candidate.Winners = option.Value
			case "follows":
				candidate.Follows = option.Value
			}
			count := 0
			for _, task := range list {
				if matches(task, candidate) {
					count++
				}
			}
			result = append(result, Tab{Name: option.Name, URL: "/tasks" + candidate.Query(), Selected: candidate == filters, Count: count})
		}
		return result
	}
	effortOptions := []models.Option{{Value: allFilter, Name: "Semua"}}
	for _, option := range models.TaskEfforts() {
		effortOptions = append(effortOptions, models.Option{Value: filterKey(option.Value), Name: option.Name})
	}
	p := Page{CanManage: member.CanManageGiveaways(), Name: member.Name, Problem: problem,
		Filtered:   filters.Effort != allFilter || filters.Region != "all" || filters.Prize != "all" || filters.Winners != "all" || filters.Follows != "all",
		Tabs:       tabs(effortOptions, "effort"),
		RegionTabs: tabs([]models.Option{{Value: "all", Name: "Semua wilayah"}, {Value: "indonesia", Name: "Indonesia"}, {Value: "international", Name: "Non-Indonesia / Worldwide"}, {Value: "unknown", Name: "Wilayah belum jelas"}}, "region"),
		MetricGroups: []FilterGroup{
			{Name: "Estimasi total hadiah", Tabs: tabs(models.PrizeFilters(), "prize")},
			{Name: "Total pemenang", Tabs: tabs(models.WinnerFilters(), "winners")},
			{Name: "Total follow yang diperlukan", Tabs: tabs(models.FollowFilters(), "follows")},
		},
	}
	var pending, done []actions.Task
	for _, task := range list {
		if !matches(task, filters) {
			continue
		}
		if task.Done() {
			done = append(done, task)
		} else {
			pending = append(pending, task)
		}
	}
	p.PendingCount, p.DoneCount = len(pending), len(done)
	pendingPage := models.ClampPage(models.PageNumber(r.URL.Query(), "page"), len(pending))
	donePage := models.ClampPage(models.PageNumber(r.URL.Query(), "selesai"), len(done))
	pageQuery := taskQuery(filters, pendingPage, donePage)
	pageURL := func(key string, n int) string {
		return models.PageURL("/tasks", pageQuery, key, n)
	}
	p.PendingPages = models.NewPagination("Halaman tugas belum selesai", pendingPage, len(pending), func(n int) string { return pageURL("page", n) })
	p.DonePages = models.NewPagination("Halaman tugas selesai", donePage, len(done), func(n int) string { return pageURL("selesai", n) })
	query := "?" + pageQuery.Encode()
	p.ResultsURL = "/tasks" + query
	cards := func(list []actions.Task, pages models.Pagination) []Group {
		if len(list) == 0 {
			return nil
		}
		group := Group{}
		for _, task := range models.PageItems(list, pages) {
			card := TaskCard{Task: task, Action: fmt.Sprintf("/tasks/%d%s", task.ID, query)}
			if p.CanManage {
				card.CanManage = true
				card.TaskEfforts, card.Categories = models.TaskEfforts(), taxa.Categories
				if task.CategoryID != nil {
					card.PrizeCategoryID = *task.CategoryID
				}
				card.ClassifyURL = fmt.Sprintf("/giveaways/%d/classify%s", task.ID, query)
				card.DeleteURL = fmt.Sprintf("/giveaways/%d/delete%s", task.ID, query)
			}
			group.Tasks = append(group.Tasks, card)
		}
		return []Group{group}
	}
	p.Pending, p.Done = cards(pending, p.PendingPages), cards(done, p.DonePages)
	if wantsResults(r) {
		return web.View("task-results", p).WithStatus(status)
	}
	return web.View("tasks", p).WithStatus(status)
}

func filterKey(effort string) string {
	if effort == "" {
		return ungroupedFilter
	}
	return effort
}

func matches(task actions.Task, f models.TaskFilters) bool {
	return (f.Effort == allFilter || f.Effort == filterKey(task.TaskEffort)) &&
		(f.Region == "all" || f.Region == task.RegionKey()) &&
		(f.Prize == "all" || f.Prize == task.PrizeKey()) &&
		(f.Winners == "all" || f.Winners == task.WinnerKey()) &&
		(f.Follows == "all" || f.Follows == task.FollowKey())
}
