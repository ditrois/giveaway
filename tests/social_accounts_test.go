package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/ditrois/giveaway/actions"
	"github.com/ditrois/giveaway/models"
	"go.laravel.com/db"
)

func TestMemberManagesOnlyTheirOwnSocialAccounts(t *testing.T) {
	c := newWorkspace(t)
	const settings = "/settings/accounts"
	c.Get(settings).AssertRedirect("/login")
	c.Post(settings, url.Values{"handle": {"someone"}, "platform": {"instagram"}}).AssertStatus(http.StatusUnauthorized)
	loginAs(t, c, "ersa", "Ersa")
	c.Get(settings).AssertOK().AssertSee("Akun media sosial").AssertSee("Belum ada akun aktif")
	c.Post(settings, url.Values{"handle": {"https://example.test/ersa"}, "platform": {"instagram"}}).AssertUnprocessable().AssertSee("bukan tautan")
	c.Post(settings, url.Values{"handle": {"@ersa"}, "platform": {"website"}}).AssertUnprocessable().AssertSee("platform media sosial")
	c.WithHeader("Sec-Fetch-Site", "cross-site").Post(settings, url.Values{"handle": {"csrf"}, "platform": {"instagram"}}).AssertStatus(419)
	c.Post(settings, url.Values{"handle": {" @Ersa "}, "platform": {"instagram"}, "member": {"jyo"}}).AssertRedirect(settings).AssertSee("@Ersa")
	c.Post(settings, url.Values{"handle": {"ersa"}, "platform": {"instagram"}}).AssertUnprocessable().AssertSee("sudah terdaftar")
	c.Post(settings, url.Values{"handle": {"ersa"}, "platform": {"tiktok"}}).AssertRedirect(settings).AssertSee("TikTok")
	id, err := db.SelectOne[int64](c.Context(), "SELECT id FROM social_accounts WHERE member='ersa' AND platform='instagram'")
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("%s/%d", settings, id)
	c.Post(path, url.Values{"action": {"rename"}, "handle": {"ersa_ig"}, "platform": {"tiktok"}}).AssertRedirect(settings).AssertSee("@ersa_ig")
	account, err := db.SelectOne[models.SocialAccount](c.Context(), "SELECT id,platform,handle,archived_at FROM social_accounts WHERE id=?", id)
	if err != nil || account.Platform != "instagram" || account.Handle != "ersa_ig" {
		t.Fatalf("wrong account after rename: %+v, %v", account, err)
	}
	c.Post("/logout", nil).AssertRedirect("/login")
	loginAs(t, c, "jyo", "Jyo")
	c.Get(settings).AssertOK().AssertDontSee("@ersa_ig")
	c.Post(path, url.Values{"action": {"rename"}, "handle": {"bukan_milik_jyo"}}).AssertNotFound()
	c.Post(path, url.Values{"action": {"archive"}}).AssertNotFound()
	c.Post(path, url.Values{"action": {"restore"}}).AssertNotFound()
	c.Post(settings, url.Values{"handle": {"ersa_ig"}, "platform": {"instagram"}}).AssertRedirect(settings)
}

func TestTasksMatchPlatformAndTrackEachAccount(t *testing.T) {
	c := newWorkspace(t)
	now := time.Date(2030, 4, 10, 8, 0, 0, 0, time.UTC)
	c.TravelTo(now)
	const settings = "/settings/accounts"
	for _, spec := range []struct{ member, platform, handle string }{
		{"ersa", "instagram", "ersa"}, {"ersa", "instagram", "ersa2"}, {"ersa", "tiktok", "ersa_tt"}, {"jyo", "instagram", "jyo_ig"},
	} {
		if err := actions.CreateSocialAccount(c.Context(), spec.member, spec.platform, spec.handle); err != nil {
			t.Fatal(err)
		}
	}
	accountID := func(handle string) int64 {
		id, err := db.SelectOne[int64](c.Context(), "SELECT id FROM social_accounts WHERE handle=?", handle)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	makeTask := func(title, platform string, days int) string {
		deadline := now.AddDate(0, 0, days).Unix()
		id, err := actions.Save(c.Context(), models.Giveaway{Title: title, Platform: platform, Status: "open", SourceURL: "https://example.test/" + platform + strconv.Itoa(days), TimeZone: "UTC", DeadlineUnix: &deadline}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("/tasks/%d?effort=all", id)
	}
	ig := makeTask("Program Instagram", "instagram", 1)
	tiktok := makeTask("Program TikTok", "tiktok", 2)
	makeTask("Program situs web", "website", 3)
	set := func(id int64, state string) url.Values {
		return url.Values{"state": {state}, "account_id": {strconv.FormatInt(id, 10)}}
	}
	loginAs(t, c, "ersa", "Ersa")
	c.Get("/tasks?effort=all").AssertOK().AssertSee("Tandai selesai untuk akun IG @ersa</button>").AssertSee("Tandai selesai untuk akun IG @ersa2").
		AssertSee("Tandai selesai untuk akun TikTok @ersa_tt").AssertDontSee("@jyo_ig").AssertSeeHTML(`value="done">Tandai selesai</button>`)
	for _, bad := range []int64{0, accountID("jyo_ig"), accountID("ersa_tt")} {
		c.Post(ig, set(bad, "done")).AssertStatus(http.StatusConflict)
	}
	c.Post(tiktok, set(accountID("ersa"), "done")).AssertStatus(http.StatusConflict)
	c.Post(ig, set(accountID("ersa"), "done")).AssertRedirect("/tasks?effort=all").AssertSee("1 dari 2 akun selesai").
		AssertSee("Batalkan selesai untuk akun IG @ersa</button>").AssertSee("Tandai selesai untuk akun IG @ersa2")
	c.Post(ig, set(accountID("ersa"), "done")).AssertRedirect("/tasks?effort=all").AssertSee("1 dari 2 akun selesai")
	c.Post(ig, set(accountID("ersa2"), "done")).AssertRedirect("/tasks?effort=all").AssertSee("2 dari 2 akun selesai").
		AssertSeeInOrder("Program TikTok", "Program situs web", "Program Instagram")
	c.Post(ig, set(accountID("ersa2"), "pending")).AssertRedirect("/tasks?effort=all").AssertSee("1 dari 2 akun selesai").
		AssertSeeInOrder("Program Instagram", "Program TikTok")
	firstID := accountID("ersa")
	accountPath := fmt.Sprintf("%s/%d", settings, firstID)
	c.Post(accountPath, url.Values{"action": {"rename"}, "handle": {"ersa_baru"}}).AssertRedirect(settings)
	c.Get("/tasks?effort=all").AssertSee("Batalkan selesai untuk akun IG @ersa_baru")
	c.Post(accountPath, url.Values{"action": {"archive"}}).AssertRedirect(settings).AssertSee("Akun diarsipkan")
	c.Get("/tasks?effort=all").AssertDontSee("@ersa_baru").AssertSee("0 dari 1 akun selesai")
	c.Post(ig, set(firstID, "pending")).AssertStatus(http.StatusConflict)
	c.Post(accountPath, url.Values{"action": {"restore"}}).AssertRedirect(settings)
	c.Get("/tasks?effort=all").AssertSee("Batalkan selesai untuk akun IG @ersa_baru")
	c.Post("/logout", nil).AssertRedirect("/login")
	loginAs(t, c, "jyo", "Jyo")
	c.Get("/tasks?effort=all").AssertSee("Tandai selesai untuk akun IG @jyo_ig").AssertSee("Tambahkan akun TikTok").AssertDontSee("@ersa")
	c.Post("/logout", nil).AssertRedirect("/login")
	c.TravelTo(now.AddDate(0, 0, 1))
	loginAs(t, c, "jyo", "Jyo")
	c.Post(ig, set(accountID("jyo_ig"), "done")).AssertStatus(http.StatusConflict).AssertDontSee("Program Instagram")
}
