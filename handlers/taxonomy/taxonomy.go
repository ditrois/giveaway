package taxonomy

import (
	"errors"
	"net/http"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/web"
)

type Page struct {
	actions.Taxonomy
	Problem                   string
	CategoryPages, LabelPages models.Pagination
}
type Input struct {
	Name string `json:"name"`
}

func Index(r *web.Request) *web.Response { return render(r, "", http.StatusOK) }

func Store(r *web.Request) *web.Response { return save(r, 0) }

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("taxon")
	if err != nil {
		return web.Fail(err)
	}
	if id <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	return save(r, id)
}

func save(r *web.Request, id int64) *web.Response {
	kind := r.PathValue("kind")
	if kind != "categories" && kind != "labels" {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Bind[Input]()
	if err != nil {
		return web.Fail(err)
	}
	err = actions.SaveTaxon(r, kind, id, input.Name)
	if errors.Is(err, actions.ErrTaxonName) || errors.Is(err, actions.ErrDuplicateTaxon) || errors.Is(err, actions.ErrTaxonomy) {
		return render(r, err.Error(), http.StatusUnprocessableEntity)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/taxonomy").WithStatus(http.StatusSeeOther)
}

func render(r *web.Request, problem string, status int) *web.Response {
	taxa, err := actions.Taxa(r)
	if err != nil {
		return web.Fail(err)
	}
	q := r.URL.Query()
	models.SetPage(q, "kategori", models.ClampPage(models.PageNumber(q, "kategori"), len(taxa.Categories)))
	models.SetPage(q, "label", models.ClampPage(models.PageNumber(q, "label"), len(taxa.Labels)))
	p := Page{Taxonomy: taxa, Problem: problem,
		CategoryPages: models.NewPagination("Halaman kategori", models.PageNumber(q, "kategori"), len(taxa.Categories), func(n int) string {
			return models.PageURL("/taxonomy", q, "kategori", n)
		}),
		LabelPages: models.NewPagination("Halaman label", models.PageNumber(q, "label"), len(taxa.Labels), func(n int) string {
			return models.PageURL("/taxonomy", q, "label", n)
		}),
	}
	p.Categories = models.PageItems(p.Categories, p.CategoryPages)
	p.Labels = models.PageItems(p.Labels, p.LabelPages)
	return web.View("taxonomy", p).WithStatus(status)
}
