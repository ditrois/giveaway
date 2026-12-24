package tests

import (
	"net/url"
	"testing"
)

func TestLinkInboxDeduplicatesInstagramPosts(t *testing.T) {
	c := newWorkspace(t)
	login(t, c)
	c.Get("/tautan").AssertOK().AssertSee("Kotak tautan")
	c.Post("/tautan", url.Values{"links": {"https://instagram.com/p/AbC123/?igsh=tracking\nhttps://www.instagram.com/p/AbC123/\nhttps://www.instagram.com/reel/Def456/"}}).
		AssertOK().AssertSee("2 tautan disimpan; 1 duplikat dilewati.").AssertSee("Menunggu pemeriksaan")
	c.Get("/giveaways/new?source_url=https%3A%2F%2Fwww.instagram.com%2Fp%2FAbC123%2F").AssertOK().
		AssertSeeHTML(`value="https://www.instagram.com/p/AbC123/"`)
	c.Post("/tautan", url.Values{"links": {"not-a-url"}}).AssertSee("Ada tautan tidak valid")
}
