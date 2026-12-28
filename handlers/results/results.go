package results

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

type Tab struct {
	Value, Name, URL string
	Count            int
	Current          bool
}
type IndexPage struct {
	Rows  []actions.ResultTask
	Tabs  []Tab
	Pages models.Pagination
}

func Index(r *web.Request) *web.Response {
	state := r.URL.Query().Get("state")
	if state == "" {
		state = "outstanding"
	}
	if state != "outstanding" && state != "all" && !actions.HasOption(models.ResultStates(), state) {
		return web.Abort(http.StatusBadRequest)
	}
	page := models.PageNumber(r.URL.Query(), "page")
	rows, total, counts, err := actions.ResultTasks(r, state, page)
	if err != nil {
		return web.Fail(err)
	}
	options := append([]models.Option{{Value: "outstanding", Name: "Perlu dicek"}}, models.ResultStates()...)
	options = append(options, models.Option{Value: "all", Name: "Semua"})
	p := IndexPage{Rows: rows, Pages: models.NewPagination("Halaman cek pemenang", page, total, func(n int) string {
		return models.PageURL("/hasil", url.Values{"state": {state}}, "page", n)
	})}
	for _, option := range options {
		n := 0
		for _, c := range counts {
			if option.Value == "all" || option.Value == c.State || (option.Value == "outstanding" && (c.State == "pending" || c.State == "waiting")) {
				n += c.Total
			}
		}
		p.Tabs = append(p.Tabs, Tab{Value: option.Value, Name: option.Name, URL: "/hasil?state=" + option.Value, Count: n, Current: state == option.Value})
	}
	return web.View("results", p)
}

type FormPage struct {
	Giveaway         models.Giveaway
	Result           models.GiveawayResult
	Input            actions.ResultInput
	Participants     []actions.ResultParticipant
	States, Outcomes []models.Option
	Problems         []string
	Saved            bool
}

func Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	g, err := actions.Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	review, err := actions.FindResult(r, id)
	if err != nil {
		return web.Fail(err)
	}
	f := actions.ResultInput{Revision: g.Revision, State: review.State, TeamOutcome: review.TeamOutcome, Notes: review.Notes, ResultsURL: g.ResultsURL, WinnerDetails: g.WinnerDetails, AnnouncedAt: validation.Sometimes[*string]{Value: &g.AnnouncedAt, Present: true}}
	return form(r, g, f, nil, http.StatusOK)
}

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("giveaway")
	if err != nil {
		return web.Fail(err)
	}
	g, err := actions.Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	f, err := r.Bind[actions.ResultInput]()
	if err != nil {
		return web.Fail(err)
	}
	if f.Revision < 1 {
		return web.Abort(http.StatusBadRequest)
	}
	f, problems := actions.ValidateResult(f)
	problems = append(problems, actions.ValidateResultSchedule(g, f)...)
	if len(problems) > 0 {
		return form(r, g, f, problems, http.StatusUnprocessableEntity)
	}
	err = actions.SaveResult(r, id, workspace.Current(r).ID, f)
	if errors.Is(err, actions.ErrStale) {
		return form(r, g, f, []string{err.Error() + " Muat ulang halaman sebelum menyimpan kembali; salin dulu perubahan Anda."}, http.StatusConflict)
	}
	if errors.Is(err, actions.ErrResultIneligible) {
		return web.Abort(http.StatusConflict)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(fmt.Sprintf("/giveaways/%d/results?saved=1", id)).WithStatus(http.StatusSeeOther)
}

func form(r *web.Request, g models.Giveaway, f actions.ResultInput, problems []string, status int) *web.Response {
	eligible, err := actions.ResultEligible(r, g.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !eligible {
		return web.Abort(http.StatusNotFound)
	}
	review, err := actions.FindResult(r, g.ID)
	if err != nil {
		return web.Fail(err)
	}
	participants, err := actions.ResultParticipants(r, g.ID)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("result-form", FormPage{Giveaway: g, Result: review, Input: f, Participants: participants, States: models.ResultStates(), Outcomes: models.TeamOutcomes(), Problems: problems, Saved: status == http.StatusOK && r.URL.Query().Get("saved") == "1"}).WithStatus(status)
}
