package models

import "time"

const DefaultDeadlineDays = 3

// TaskDeadlineUnix is a workspace planning cutoff, not a fabricated organizer
// deadline. Official dates always win, and edits never reset the creation time.
func (g Giveaway) TaskDeadlineUnix() *int64 {
	if g.DeadlineUnix != nil {
		return g.DeadlineUnix
	}
	if g.EndsAt != "" || g.CreatedAt.IsZero() {
		return nil
	}
	n := g.CreatedAt.Add(DefaultDeadlineDays * 24 * time.Hour).Unix()
	if g.AnnouncedAt != "" && g.AnnouncedUnix != nil {
		if before := *g.AnnouncedUnix - 24*60*60; before < n {
			n = before
		}
	}
	return &n
}

func (g Giveaway) TemporaryDeadline() bool {
	return g.EndsAt == "" && g.DeadlineUnix == nil && !g.CreatedAt.IsZero()
}

func (g Giveaway) DeadlineNotice() string {
	if !g.TemporaryDeadline() {
		return ""
	}
	return "Tenggat sementara: yang lebih awal antara 3 hari sejak ditambahkan atau 1 hari sebelum pengumuman. Bukan deadline resmi penyelenggara; periksa sumber sebelum ikut. Tenggat ini tidak bergeser saat program diedit."
}
