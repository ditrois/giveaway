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

func TestExplicitRefreshKeepsOriginalCreationAndAnnouncementCap(t *testing.T) {
	base := time.Date(2027, 1, 1, 15, 17, 59, 0, time.UTC)
	n := base.Unix()
	g := Giveaway{CreatedAt: base.Add(-8 * 24 * time.Hour), TimeZone: "Asia/Jakarta", TemporaryDeadlineBaseUnix: &n}
	if *g.TaskDeadlineUnix() != base.Add(72*time.Hour).Unix() || !strings.Contains(g.Deadline(), "4 Januari 2027 · 22:17 · sementara") {
		t.Fatal("refresh not used", g.Deadline())
	}
	if !strings.Contains(g.DeadlineNotice(), "1 Januari 2027 · 22:17") || !strings.Contains(g.DeadlineNotice(), "Tanggal penambahan asli tetap utuh") {
		t.Fatal("refresh not explained", g.DeadlineNotice())
	}
	for _, hours := range []time.Duration{48, 80, 120, -24} {
		ann := base.Add(hours * time.Hour).Unix()
		g.AnnouncedAt, g.AnnouncedUnix = "recorded", &ann
		want := min(n+72*60*60, ann-24*60*60)
		if *g.TaskDeadlineUnix() != want {
			t.Fatal("announcement cap ignored", hours)
		}
		g.UpdatedAt = base.Add(1000 * time.Hour)
		if *g.TaskDeadlineUnix() != want {
			t.Fatal("ordinary edit reset refresh")
		}
	}
	g.AnnouncedAt, g.AnnouncedUnix = "", nil
	if g.WinnerCheckUnix() != nil {
		t.Fatal("refresh invented official ending or announcement")
	}
	official := base.Add(200 * time.Hour).Unix()
	g.DeadlineUnix = &official
	if *g.TaskDeadlineUnix() != official || g.TemporaryDeadline() || g.DeadlineNotice() != "" {
		t.Fatal("refresh overrode official deadline")
	}
}
