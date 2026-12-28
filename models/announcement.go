package models

import (
	"errors"
	"strings"
	"time"
	_ "time/tzdata"
)

// ParseAnnouncement never uses the server's local zone. A blank value means the
// organizer has not supplied a schedule, not a confirmed announcement date.
func ParseAnnouncement(value, zone string, deadline *int64) (*int64, error) {
	if value == "" {
		return nil, nil
	}
	invalid := errors.New("Waktu pengumuman harus berupa tanggal dan waktu setempat yang valid, dengan zona waktu program yang valid.")
	if zone != "UTC" && (!strings.Contains(zone, "/") || strings.HasPrefix(zone, "/") || strings.Contains(zone, "..")) {
		return nil, invalid
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || len(zone) > 64 {
		return nil, invalid
	}
	t, err := time.ParseInLocation("2006-01-02T15:04", value, loc)
	if err != nil || t.Format("2006-01-02T15:04") != value || t.Year() < 1900 || t.Year() > 9999 {
		return nil, invalid
	}
	n := t.Unix()
	if deadline != nil && n < *deadline {
		return nil, errors.New("Pengumuman tidak boleh mendahului batas waktu.")
	}
	return &n, nil
}

func (g Giveaway) WinnerCheckUnix() *int64 {
	if g.AnnouncedAt != "" {
		// Invalid legacy schedules must not silently use the deadline fallback.
		return g.AnnouncedUnix
	}
	if g.DeadlineUnix == nil {
		return nil
	}
	n := *g.DeadlineUnix + 24*60*60
	return &n
}

func (g Giveaway) WinnerCheckDisplay() string {
	n := g.WinnerCheckUnix()
	if n == nil {
		return "Jadwal belum dapat ditentukan"
	}
	loc, err := time.LoadLocation(g.TimeZone)
	if err != nil {
		return "Zona waktu perlu diperbaiki"
	}
	return displayDate(time.Unix(*n, 0).In(loc).Format("2006-01-02T15:04")) + " · " + g.TimeZone
}
