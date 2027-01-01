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
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/date"
	"go.laravel.com/web"
)

type IndexPage struct {
	actions.Taxonomy
	Filters             actions.Filters
	Rows                []models.Giveaway
	Statuses, Platforms []models.Option
	Pages               models.Pagination
	HasFilters          bool
	CanManage           bool
}

type FormPage struct {
	actions.Taxonomy
	Input               actions.Input
	Statuses, Platforms []models.Option
	TaskEfforts         []models.Option
	Problems            []string
	Chosen              map[int64]bool
	CategoryID          int64
	ID                  int64
	CanClassify         bool
}

type ShowPage struct {
	Giveaway        models.Giveaway
	Result          models.GiveawayResult
	CanRecordResult bool
	PastDeadline    bool
	CanManage       bool
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[actions.Filters]()
	if err != nil {
		return web.Fail(err)
	}
	f.Q = strings.TrimSpace(f.Q)
	if len(f.Q) > 500 || f.Category < 0 || f.Label < 0 || f.Page < 0 || f.Page > 100000 {
		return web.Abort(http.StatusBadRequest)
	}
	if f.Status != "" && !actions.HasOption(models.Statuses(), f.Status) {
		return web.Abort(http.StatusBadRequest)
	}
	if f.Platform != "" && !actions.HasOption(models.Platforms(), f.Platform) {
		return web.Abort(http.StatusBadRequest)
	}
	if f.Page == 0 {
		f.Page = 1
	}
	rows, total, err := actions.List(r, f)
	if err != nil {
		return web.Fail(err)
	}
	taxa, err := actions.Taxa(r)
	if err != nil {
		return web.Fail(err)
	}
	p := IndexPage{CanManage: workspace.Current(r).CanManageGiveaways(), Taxonomy: taxa, Filters: f, Rows: rows, Statuses: models.Statuses(), Platforms: models.Platforms(),
		HasFilters: f.Q != "" || f.Status != "" || f.Platform != "" || f.Category != 0 || f.Label != 0}
	p.Pages = models.NewPagination("Halaman katalog", f.Page, total, func(page int) string { return pageURL(f, page) })
	return web.View("index", p)
}

func Show(r *web.Request) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	g, err := actions.Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	result, err := actions.FindResult(r, id)
	if err != nil {
		return web.Fail(err)
	}
	eligible, err := actions.ResultEligible(r, id)
	if err != nil {
		return web.Fail(err)
	}
	deadline := g.TaskDeadlineUnix()
	return web.View("show", ShowPage{Result: result, CanRecordResult: eligible, CanManage: workspace.Current(r).CanManageGiveaways(), Giveaway: g, PastDeadline: deadline != nil && *deadline <= date.Now(r).Unix()})
}

func Create(r *web.Request) *web.Response {
	f := actions.Input{Status: "draft", Platform: "instagram", TimeZone: "Asia/Jakarta"}
	if raw := r.URL.Query().Get("source_url"); len(raw) <= 2048 {
		if normalized, err := actions.NormalizeURL(raw); err == nil {
			f.SourceURL = normalized
			if !strings.HasPrefix(normalized, "https://www.instagram.com/") {
				f.Platform = "website"
			}
		}
	}
	return form(r, 0, f, nil, http.StatusOK)
}

func Store(r *web.Request) *web.Response { return save(r, 0) }

func Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	g, err := actions.Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	f := actions.Input{Title: g.Title, Organizer: g.Organizer, SourceURL: g.SourceURL, Platform: g.Platform, Status: g.Status, Summary: g.Summary,
		Prizes: g.Prizes, PrizeValue: g.PrizeValue, Eligibility: g.Eligibility, Region: g.Region, EntrySteps: g.EntrySteps, TaskEffort: g.TaskEffort, StartsAt: g.StartsAt, EndsAt: g.EndsAt,
		AnnouncedAt: g.AnnouncedAt, TimeZone: g.TimeZone, RulesURL: g.RulesURL, ResultsURL: g.ResultsURL, WinnerDetails: g.WinnerDetails, Notes: g.Notes, Revision: g.Revision}
	if g.CategoryID != nil {
		f.Category = strconv.FormatInt(*g.CategoryID, 10)
	}
	if g.WinnerCount != nil {
		f.WinnerCount = strconv.FormatInt(*g.WinnerCount, 10)
	}
	if g.EstimatedPrizeIDR != nil {
		f.EstimatedPrizeIDR = strconv.FormatInt(*g.EstimatedPrizeIDR, 10)
	}
	if g.RequiredFollowCount != nil {
		f.RequiredFollowCount = strconv.FormatInt(*g.RequiredFollowCount, 10)
	}

	for _, label := range g.Labels {
		f.Labels = append(f.Labels, strconv.FormatInt(label.ID, 10))
	}
	return form(r, id, f, nil, http.StatusOK)
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	if id <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	return save(r, id)
}

func save(r *web.Request, id int64) *web.Response {
	input, err := r.Bind[actions.Input]()
	if err != nil {
		return web.Fail(err)
	}
	if id != 0 && input.Revision < 1 {
		return web.Abort(http.StatusBadRequest)
	}
	g, labelIDs, problems := actions.Validate(input)
	if len(problems) > 0 {
		return form(r, id, input, problems, http.StatusUnprocessableEntity)
	}
	if id != 0 && !workspace.Current(r).CanManageGiveaways() {
		existing, err := actions.Find(r, id)
		if err != nil {
			return web.Fail(err)
		}
		if existing.TaskEffort != g.TaskEffort || !sameCategory(existing.CategoryID, g.CategoryID) {
			return web.Abort(http.StatusForbidden)
		}
	}
	g.ID = id
	saved, err := actions.Save(r, g, labelIDs)
	if errors.Is(err, actions.ErrStale) {
		return form(r, id, input, []string{err.Error()}, http.StatusConflict)
	}
	if errors.Is(err, actions.ErrDuplicateSource) || errors.Is(err, actions.ErrTaxonomy) {
		return form(r, id, input, []string{err.Error()}, http.StatusUnprocessableEntity)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(fmt.Sprintf("/giveaways/%d", saved)).WithStatus(http.StatusSeeOther)
}

func form(r *web.Request, id int64, input actions.Input, problems []string, status int) *web.Response {
	taxa, err := actions.Taxa(r)
	if err != nil {
		return web.Fail(err)
	}
	chosen := make(map[int64]bool)
	for _, label := range input.Labels {
		if n, err := strconv.ParseInt(label, 10, 64); err == nil {
			chosen[n] = true
		}
	}
	category, _ := strconv.ParseInt(input.Category, 10, 64)
	return web.View("form", FormPage{CanClassify: id == 0 || workspace.Current(r).CanManageGiveaways(), Taxonomy: taxa, Input: input, Statuses: models.Statuses(), Platforms: models.Platforms(), TaskEfforts: models.TaskEfforts(), Problems: problems, Chosen: chosen, CategoryID: category, ID: id}).WithStatus(status)
}

func pageURL(f actions.Filters, page int) string {
	values := url.Values{"page": {strconv.Itoa(page)}}
	if f.Q != "" {
		values.Set("q", f.Q)
	}
	if f.Status != "" {
		values.Set("status", f.Status)
	}
	if f.Platform != "" {
		values.Set("platform", f.Platform)
	}
	if f.Category != 0 {
		values.Set("category", strconv.FormatInt(f.Category, 10))
	}
	if f.Label != 0 {
		values.Set("label", strconv.FormatInt(f.Label, 10))
	}
	return "/?" + values.Encode()
}

func sameCategory(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
