package models

type SocialAccount struct {
	ID               int64
	Platform, Handle string
	ArchivedAt       *int64
	ExcludedEfforts  map[string]bool `db:"-"`
}

func SocialPlatforms() []Option {
	return []Option{{"instagram", "Instagram"}, {"tiktok", "TikTok"}, {"facebook", "Facebook"}, {"youtube", "YouTube"}, {"x", "X"}}
}

func (a SocialAccount) PlatformName() string { return (Giveaway{Platform: a.Platform}).PlatformName() }
