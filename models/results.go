package models

import "time"

// GiveawayResult is a shared review, not a completion of an individual entry.
// WinnerDetails and ResultsURL remain on Giveaway for compatibility with the catalogue.
type GiveawayResult struct {
	State, TeamOutcome, Notes, CheckedBy string
	CheckedAt                            int64
}

func ResultStates() []Option {
	return []Option{{"pending", "Belum diperiksa"}, {"waiting", "Belum diumumkan"}, {"recorded", "Pemenang dicatat"}, {"unavailable", "Hasil tidak tersedia"}}
}

func TeamOutcomes() []Option {
	return []Option{{"unknown", "Belum diketahui"}, {"won", "Ada anggota tim menang"}, {"not_won", "Tim tidak menang (sudah diverifikasi)"}}
}

func (r GiveawayResult) StateName() string {
	for _, o := range ResultStates() {
		if o.Value == r.State {
			return o.Name
		}
	}
	return "Belum diperiksa"
}

func (r GiveawayResult) OutcomeName() string {
	for _, o := range TeamOutcomes() {
		if o.Value == r.TeamOutcome {
			return o.Name
		}
	}
	return "Belum diketahui"
}

func (r GiveawayResult) CheckedDisplay() string {
	if r.CheckedAt == 0 {
		return ""
	}
	loc, _ := time.LoadLocation("Asia/Jakarta")
	return displayDate(time.Unix(r.CheckedAt, 0).In(loc).Format("2006-01-02T15:04")) + " WIB"
}

func (r GiveawayResult) CheckerName() string {
	switch r.CheckedBy {
	case "jyo":
		return "Jyo"
	case "devi":
		return "Devi"
	case "prema":
		return "Prema"
	case "ersa":
		return "Ersa"
	}
	return ""
}
