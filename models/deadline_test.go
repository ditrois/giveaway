package models

import (
	"strings"
	"testing"
	"time"
)

func TestTaskDeadlineUsesCreationAndCapsBeforeAnnouncement(t *testing.T) {
	created := time.Date(2030, 1, 1, 12, 34, 56, 0, time.UTC)
	for _, spec := range []struct {
		name      string
		announced time.Time
		want      time.Time
	}{
		{"three days", time.Time{}, created.Add(72 * time.Hour)},
		{"earlier announcement", created.Add(48 * time.Hour), created.Add(24 * time.Hour)},
		{"announcement inside safety day", created.Add(80 * time.Hour), created.Add(56 * time.Hour)},
		{"later announcement", created.Add(120 * time.Hour), created.Add(72 * time.Hour)},
		{"already past", created.Add(-24 * time.Hour), created.Add(-48 * time.Hour)},
	} {
		t.Run(spec.name, func(t *testing.T) {
			g := Giveaway{CreatedAt: created, UpdatedAt: created.Add(24 * time.Hour), TimeZone: "Asia/Makassar"}
			if !spec.announced.IsZero() {
				n := spec.announced.Unix()
				g.AnnouncedUnix = &n
				g.AnnouncedAt = "recorded"
			}
			if n := g.TaskDeadlineUnix(); n == nil || *n != spec.want.Unix() {
				t.Fatalf("cutoff=%v want %d", n, spec.want.Unix())
			}
			if !g.TemporaryDeadline() || !strings.Contains(g.Deadline(), "sementara") || g.DeadlineNotice() == "" {
				t.Fatal("temporary date lacks warning")
			}
			g.UpdatedAt = created.Add(1000 * time.Hour)
			if *g.TaskDeadlineUnix() != spec.want.Unix() {
				t.Fatal("edit extended original cutoff")
			}
		})
	}
	for _, zone := range []string{"UTC", "Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura", "America/New_York"} {
		g := Giveaway{CreatedAt: created, TimeZone: zone}
		if *g.TaskDeadlineUnix() != created.Add(72*time.Hour).Unix() {
			t.Fatal("zone changed instant")
		}
	}
	if (Giveaway{}).TaskDeadlineUnix() != nil {
		t.Fatal("invented creation time")
	}
	if (Giveaway{CreatedAt: created, EndsAt: "invalid"}).TaskDeadlineUnix() != nil {
		t.Fatal("malformed official date became temporary")
	}
	n := created.Add(200 * time.Hour).Unix()
	g := Giveaway{CreatedAt: created, DeadlineUnix: &n, TimeZone: "UTC"}
	if *g.TaskDeadlineUnix() != n || g.TemporaryDeadline() || strings.Contains(g.Deadline(), "sementara") {
		t.Fatal("overwrote official cutoff")
	}
	// A workspace cutoff must not be asserted as an official end/announcement.
	if (Giveaway{CreatedAt: created}).WinnerCheckUnix() != nil {
		t.Fatal("temporary task cutoff invented a winner schedule")
	}
}
