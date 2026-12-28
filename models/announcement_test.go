package models

import (
	"strings"
	"testing"
	"time"
)

func TestAnnouncementParsingAndFallback(t *testing.T) {
	for _, spec := range []struct{ value, zone string }{
		{"2030-01-02T07:00", "Asia/Jakarta"}, {"2030-01-02T08:00", "Asia/Makassar"},
		{"2030-01-02T09:00", "Asia/Jayapura"}, {"2030-01-02T00:00", "UTC"},
	} {
		n, err := ParseAnnouncement(spec.value, spec.zone, nil)
		if err != nil || n == nil || *n != time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC).Unix() {
			t.Fatal("incorrect zone conversion", spec, n, err)
		}
	}
	for _, spec := range []struct{ value, zone string }{
		{"2030-02-30T00:00", "UTC"}, {"2030-01-02", "UTC"}, {"1899-12-31T00:00", "UTC"},
		{"2030-01-02T00:00", "Local"}, {"2030-01-02T00:00", ""}, {"2030-01-02T00:00", "../Asia/Jakarta"},
		{"2030-01-02T00:00", "Bad/Zone"}, {"2030-01-02T00:00Z", "UTC"},
	} {
		if _, err := ParseAnnouncement(spec.value, spec.zone, nil); err == nil {
			t.Fatal("accepted invalid date/zone", spec)
		}
	}
	if n, err := ParseAnnouncement("", "UTC", nil); err != nil || n != nil {
		t.Fatal("empty schedule is not unknown", n, err)
	}
	deadline := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC).Unix()
	if _, err := ParseAnnouncement("2030-01-01T23:59", "UTC", &deadline); err == nil {
		t.Fatal("announcement before deadline accepted")
	}
	g := Giveaway{DeadlineUnix: &deadline, TimeZone: "Asia/Jakarta"}
	if n := g.WinnerCheckUnix(); n == nil || *n != deadline+86400 || !strings.Contains(g.WinnerCheckDisplay(), "3 Januari 2030 · 07:00") {
		t.Fatal("incorrect 24 hour fallback", g.WinnerCheckDisplay())
	}
	g.AnnouncedAt = "broken legacy value"
	if g.WinnerCheckUnix() != nil {
		t.Fatal("invalid explicit announcement silently fell back")
	}
	if (Giveaway{}).WinnerCheckUnix() != nil {
		t.Fatal("invented a date without schedule/deadline")
	}
}
