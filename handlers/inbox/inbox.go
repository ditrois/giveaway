package inbox

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"github.com/ditrois/giveaway/workspace"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

type Item struct {
	ID                 int64
	SourceURL, AddedBy string
	CreatedAt          int64
	GiveawayID         *int64
}

func (i Item) ReviewURL() string { return "/giveaways/new?source_url=" + url.QueryEscape(i.SourceURL) }
func (i Item) Date() string {
	loc, _ := time.LoadLocation("Asia/Jakarta")
	return time.Unix(i.CreatedAt, 0).In(loc).Format("02 Jan 2006 15:04")
}

type Page struct {
	Items          []Item
	Input, Message string
	Problems       []string
	Pages          models.Pagination
}

func render(r *web.Request, input, message string, problems []string, status int) *web.Response {
	total, err := db.SelectOne[int](r, `SELECT count(*) FROM link_inbox`)
	if err != nil {
		return web.Fail(err)
	}
	pages := models.NewPagination("Halaman kotak tautan", models.PageNumber(r.URL.Query(), "page"), total, func(n int) string {
		return models.PageURL("/tautan", nil, "page", n)
	})
	items, err := db.Select[Item](r, `SELECT i.id,i.source_url,i.added_by,i.created_at,
		(SELECT g.id FROM giveaways g WHERE g.source_url=i.source_url AND g.deleted_at IS NULL) AS giveaway_id
		FROM link_inbox i ORDER BY i.created_at DESC,i.id DESC LIMIT ? OFFSET ?`, models.PageSize, pages.Offset())
	if err != nil {
		return web.Fail(err)
	}
	return web.View("inbox", Page{Items: items, Input: input, Message: message, Problems: problems, Pages: pages}).WithStatus(status)
}

func Index(r *web.Request) *web.Response { return render(r, "", "", nil, http.StatusOK) }

func Store(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		Links string `json:"links"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if len(f.Links) > 32000 {
		return render(r, "", "", []string{"Masukkan maksimal 100 tautan per batch."}, http.StatusUnprocessableEntity)
	}
	lines := strings.Fields(f.Links)
	if len(lines) == 0 || len(lines) > 100 {
		return render(r, f.Links, "", []string{"Masukkan 1–100 tautan, satu per baris."}, http.StatusUnprocessableEntity)
	}
	added, duplicates := 0, 0
	var problems []string
	for _, raw := range lines {
		normalized, err := actions.NormalizeURL(raw)
		if err != nil || len(raw) > 2048 || len(normalized) > 2048 {
			problems = append(problems, "Ada tautan tidak valid; gunakan URL HTTP atau HTTPS maksimal 2.048 karakter.")
			continue
		}
		count, err := db.SelectOne[int](r, `SELECT count(*) FROM giveaways WHERE source_url=?`, normalized)
		if err != nil {
			return web.Fail(err)
		}
		if count > 0 {
			duplicates++
			continue
		}
		result, err := db.Exec(r, `INSERT INTO link_inbox(source_url,added_by,created_at) VALUES(?,?,?) ON CONFLICT(source_url) DO NOTHING`, normalized, workspace.Current(r).Name, time.Now().Unix())
		if err != nil {
			return web.Fail(err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return web.Fail(err)
		}
		if n == 0 {
			duplicates++
		} else {
			added++
		}
	}
	message := fmt.Sprintf("%d tautan disimpan; %d duplikat dilewati.", added, duplicates)
	return render(r, "", message, problems, http.StatusOK)
}
