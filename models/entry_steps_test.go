package models

import (
	"slices"
	"testing"
)

func TestEntryPartsLinksPlatformMentionsAndPreservesText(t *testing.T) {
	for platform, prefix := range map[string]string{
		"instagram": "https://www.instagram.com/",
		"tiktok":    "https://www.tiktok.com/@",
		"facebook":  "https://www.facebook.com/",
		"youtube":   "https://www.youtube.com/@",
		"x":         "https://x.com/",
	} {
		text := "Ikuti @contoh.id dan (@akun_2).\nEmail: info@contoh.id. URL: https://example.com/?id=@jangan #Tag"
		expected := []EntryPart{
			{Text: "Ikuti "},
			{Text: "@contoh.id", URL: prefix + "contoh.id"},
			{Text: " dan ("},
			{Text: "@akun_2", URL: prefix + "akun_2"},
			{Text: ").\nEmail: info@contoh.id. URL: https://example.com/?id=@jangan #Tag"},
		}
		if got := (Giveaway{EntrySteps: text, Platform: platform}).EntryParts(); !slices.Equal(got, expected) {
			t.Errorf("%s: got %#v, want %#v", platform, got, expected)
		}
	}
	if got := (Giveaway{EntrySteps: "Cek @contoh", Platform: "website"}).EntryParts(); !slices.Equal(got, []EntryPart{{Text: "Cek @contoh"}}) {
		t.Errorf("website has no known social platform: %#v", got)
	}
}
