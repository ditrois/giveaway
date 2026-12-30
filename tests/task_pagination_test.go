package tests

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

func TestTaskPaginationAndInlineCompletion(t *testing.T) {
	c := newWorkspace(t)
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	c.TravelTo(now)
	login(t, c)
	for _, handle := range []string{"first_account", "second_account"} {
		if err := actions.CreateSocialAccount(c.Context(), "jyo", "instagram", handle); err != nil {
			t.Fatal(err)
		}
	}
	accounts, err := actions.SocialAccounts(c.Context(), "jyo")
	if err != nil {
		t.Fatal(err)
	}
	var last int64
	for i := 1; i <= models.PageSize+1; i++ {
		deadline := now.Add(time.Duration(i) * time.Hour).Unix()
		last, err = actions.Save(c.Context(), models.Giveaway{
			Title: fmt.Sprintf("Paginated task %02d", i), SourceURL: fmt.Sprintf("https://example.test/task/%d", i),
			Status: "open", Platform: "instagram", TaskEffort: "story", Region: "Indonesia",
			TimeZone: "UTC", DeadlineUnix: &deadline,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	const query = "?effort=story&page=2&region=indonesia"
	c.Get("/tasks?effort=story&region=indonesia").AssertOK().
		AssertSeeInOrder("Paginated task 01", "Paginated task 24").
		AssertDontSee("Paginated task 25").AssertSee("1–24 dari 25")
	c.Get("/tasks" + query).AssertOK().AssertSee("25–25 dari 25").
		AssertSee("Paginated task 25").AssertDontSee("Paginated task 24")
	post := func(account int64, state string) string {
		resp := c.WithHeader("X-Task-Results", "1").Post(fmt.Sprintf("/tasks/%d%s", last, query),
			url.Values{"account_id": {strconv.FormatInt(account, 10)}, "state": {state}}).
			AssertOK().AssertSeeHTML(`id="task-results"`).AssertDontSeeHTML("<body")
		return resp.Body
	}
	post(accounts[0].ID, "done")
	c.Get("/tasks" + query).AssertSee("1 dari 2 akun selesai")
	post(accounts[1].ID, "done")
	c.Get("/tasks"+query).AssertOK().AssertSeeHTML(`data-url="/tasks?effort=story&amp;region=indonesia"`).
		AssertSeeInOrder("Paginated task 24", "Selesai", "Paginated task 25", "2 dari 2 akun selesai")
	post(accounts[1].ID, "pending")
	c.Get("/tasks" + query).AssertOK().AssertSee("25–25 dari 25").AssertSee("1 dari 2 akun selesai")
	c.TravelTo(now.Add(26 * time.Hour))
	// Keep the member signed in while verifying the expired task is rejected.
	c.WithHeader("X-Task-Results", "1").Post(fmt.Sprintf("/tasks/%d%s", last, query),
		url.Values{"account_id": {strconv.FormatInt(accounts[1].ID, 10)}, "state": {"done"}}).
		AssertStatus(409).AssertSeeHTML(`id="task-results"`).AssertDontSee("Paginated task 25")
}

func TestInboxPaginationHasNoFixedCutoff(t *testing.T) {
	c := newWorkspace(t)
	login(t, c)
	_, err := db.Exec(c.Context(), `WITH RECURSIVE numbers(n) AS
		(SELECT 1 UNION ALL SELECT n+1 FROM numbers WHERE n<501)
		INSERT INTO link_inbox(source_url,added_by,created_at)
		SELECT printf('https://example.test/inbox-%04d', n), 'Jyo', n FROM numbers`)
	if err != nil {
		t.Fatal(err)
	}
	c.Get("/tautan").AssertOK().AssertSee("1–24 dari 501").AssertSee("inbox-0501").AssertDontSee("inbox-0001")
	c.Get("/tautan?page=21").AssertOK().AssertSee("481–501 dari 501").AssertSee("inbox-0001").AssertDontSee("inbox-0501")
}
