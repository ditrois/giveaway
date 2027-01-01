package models

import (
	"fmt"
	"time"
)

type Taxon struct {
	ID   int64
	Name string
}

type Giveaway struct {
	ID                  int64
	Revision            int64
	Title               string
	Organizer           string
	SourceURL           string
	Platform            string
	Status              string
	CategoryID          *int64
	Category            string
	Summary             string
	Prizes              string
	PrizeValue          string
	WinnerCount         *int64
	EstimatedPrizeIDR   *int64
	RequiredFollowCount *int64
	Eligibility         string
	Region              string
	EntrySteps          string
	TaskEffort          string
	StartsAt            string
	EndsAt              string
	AnnouncedAt         string
	TimeZone            string
	StartsUnix          *int64
	DeadlineUnix        *int64
	AnnouncedUnix       *int64
	RulesURL            string
	ResultsURL          string
	WinnerDetails       string
	Notes               string
	CreatedAt           time.Time
	UpdatedAt           time.Time
	DeletedAt           *int64
	Labels              []Taxon `db:"-"`

	TemporaryDeadlineBaseUnix *int64
}

func (g Giveaway) DeletedDisplay() string {
	if g.DeletedAt == nil {
		return ""
	}
	return displayDate(time.Unix(*g.DeletedAt, 0).UTC().Format("2006-01-02T15:04")) + " UTC"
}

type Option struct{ Value, Name string }

func Statuses() []Option {
	return []Option{{"draft", "Draf"}, {"upcoming", "Segera dibuka"}, {"open", "Dibuka"}, {"closed", "Ditutup"}, {"announced", "Pemenang diumumkan"}, {"cancelled", "Dibatalkan"}, {"archived", "Diarsipkan"}}
}

func Platforms() []Option {
	return []Option{{"instagram", "Instagram"}, {"tiktok", "TikTok"}, {"facebook", "Facebook"}, {"youtube", "YouTube"}, {"x", "X"}, {"website", "Situs web"}, {"other", "Lainnya"}}
}

func TaskEfforts() []Option {
	return []Option{
		{"basic", "Follow, like & komen"},
		{"form", "Perlu isi formulir"},
		{"story", "Perlu unggah Story"},
		{"video", "Perlu buat video"},
		{"", "Belum dikelompokkan"},
	}
}

func (g Giveaway) TaskEffortName() string {
	for _, option := range TaskEfforts() {
		if option.Value == g.TaskEffort {
			return option.Name
		}
	}
	return "Belum dikelompokkan"
}

func (g Giveaway) StatusName() string {
	for _, option := range Statuses() {
		if option.Value == g.Status {
			return option.Name
		}
	}
	return g.Status
}

func (g Giveaway) PlatformName() string {
	for _, option := range Platforms() {
		if option.Value == g.Platform {
			return option.Name
		}
	}
	return g.Platform
}

func (g Giveaway) Deadline() string {
	if g.EndsAt == "" {
		if n := g.TaskDeadlineUnix(); n != nil {
			loc, err := time.LoadLocation(g.TimeZone)
			if err != nil {
				return "Zona waktu perlu diperbaiki"
			}
			label := displayDate(time.Unix(*n, 0).In(loc).Format("2006-01-02T15:04"))
			if g.TemporaryDeadline() {
				label += " · sementara"
			}
			return label
		}
		return "Batas waktu belum dicatat"
	}
	return displayDate(g.EndsAt)
}

func (g Giveaway) StartsDisplay() string       { return displayDate(g.StartsAt) }
func (g Giveaway) AnnouncementDisplay() string { return displayDate(g.AnnouncedAt) }

func displayDate(value string) string {
	t, err := time.Parse("2006-01-02T15:04", value)
	if err != nil {
		return value
	}
	months := [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%d %s %d · %s", t.Day(), months[t.Month()-1], t.Year(), t.Format("15:04"))
}

func (g Giveaway) Winners() int64 {
	if g.WinnerCount == nil {
		return 0
	}
	return *g.WinnerCount
}
