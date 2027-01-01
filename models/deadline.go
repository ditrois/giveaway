package models

import (
	"fmt"
	"time"
)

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
	base := g.CreatedAt.Unix()
	if g.TemporaryDeadlineBaseUnix != nil {
		base = *g.TemporaryDeadlineBaseUnix
	}
	n := base + DefaultDeadlineDays*24*60*60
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
	if g.TemporaryDeadlineBaseUnix != nil {
		loc, err := time.LoadLocation(g.TimeZone)
		if err != nil {
			loc = time.UTC
		}
		label := displayDate(time.Unix(*g.TemporaryDeadlineBaseUnix, 0).In(loc).Format("2006-01-02T15:04"))
		return fmt.Sprintf("Tenggat sementara diperbarui atas permintaan pemilik pada %s (%s): yang lebih awal antara 3 hari sejak pembaruan ini atau 1 hari sebelum pengumuman. Bukan deadline resmi penyelenggara; periksa sumber sebelum ikut. Tanggal penambahan asli tetap utuh dan edit biasa tidak mengulang hitungan ini.", label, loc.String())
	}
	return "Tenggat sementara: yang lebih awal antara 3 hari sejak ditambahkan atau 1 hari sebelum pengumuman. Bukan deadline resmi penyelenggara; periksa sumber sebelum ikut. Tenggat ini tidak bergeser saat program diedit."
}
