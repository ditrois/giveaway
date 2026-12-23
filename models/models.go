package models

import "time"

type User struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Taxon struct {
	ID   int64
	Name string
}

type Giveaway struct {
	ID            int64
	Revision      int64
	Title         string
	Organizer     string
	SourceURL     string
	Platform      string
	Status        string
	CategoryID    *int64
	Category      string
	Summary       string
	Prizes        string
	PrizeValue    string
	WinnerCount   *int64
	Eligibility   string
	Region        string
	EntrySteps    string
	StartsAt      string
	EndsAt        string
	AnnouncedAt   string
	TimeZone      string
	DeadlineUnix  *int64
	RulesURL      string
	ResultsURL    string
	WinnerDetails string
	Notes         string
	UpdatedAt     time.Time
	Labels        []Taxon `db:"-"`
}

type Option struct{ Value, Name string }

func Statuses() []Option {
	return []Option{{"draft", "Draft"}, {"upcoming", "Upcoming"}, {"open", "Open"}, {"closed", "Closed"}, {"announced", "Winners announced"}, {"cancelled", "Cancelled"}, {"archived", "Archived"}}
}

func Platforms() []Option {
	return []Option{{"instagram", "Instagram"}, {"tiktok", "TikTok"}, {"facebook", "Facebook"}, {"youtube", "YouTube"}, {"x", "X"}, {"website", "Website"}, {"other", "Other"}}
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
		return "No deadline recorded"
	}
	t, err := time.Parse("2006-01-02T15:04", g.EndsAt)
	if err != nil {
		return g.EndsAt
	}
	return t.Format("2 Jan 2006 · 15:04")
}

func (g Giveaway) Winners() int64 {
	if g.WinnerCount == nil {
		return 0
	}
	return *g.WinnerCount
}
