package models

import (
	"net/url"
	"strings"
	"unicode"
)

// TaskRegion prefers recorded geographic rules. As requested, Indonesian wording
// is an Indonesia fallback when no explicit geographic rule is recorded.
func TaskRegion(region string, wording ...string) string {
	normalize := func(s string) string {
		return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		}), " ") + " "
	}
	s := normalize(region)
	has := func(phrases ...string) bool {
		for _, p := range phrases {
			if strings.Contains(s, normalize(p)) {
				return true
			}
		}
		return false
	}
	// Worldwide and explicit foreign eligibility take precedence over mentions of Indonesia.
	if has("worldwide", "world wide", "global", "international", "internasional", "seluruh dunia", "seluruh negara", "all countries", "any country", "universal", "internationally", "non indonesia", "non indonesian", "bukan indonesia", "except indonesia", "kecuali indonesia") {
		return "international"
	}
	if has("united states", "usa", "u s a", "uk", "united kingdom", "singapore", "singapura", "malaysia", "philippines", "filipina", "australia", "canada", "india", "japan", "jepang", "thailand", "vietnam", "brunei", "europe", "european union", "north america", "new zealand", "south korea", "korea selatan") {
		return "international"
	}
	if has("indonesia", "indonesian", "warga negara indonesia", "wni", "jakarta", "jabodetabek", "bali", "jawa", "sumatra", "sumatera", "sulawesi", "kalimantan", "papua", "yogyakarta", "surabaya", "bandung", "denpasar", "gianyar") {
		return "indonesia"
	}
	// Do not mistake an explicitly worldwide campaign for local merely because
	// its instructions are translated into Indonesian.
	text := normalize(region + " " + strings.Join(wording, " "))
	for _, phrase := range []string{"worldwide", "world wide", "global giveaway", "international giveaway", "seluruh dunia", "all countries", "any country", "non indonesia", "kecuali indonesia", "except indonesia"} {
		if strings.Contains(text, normalize(phrase)) {
			return "international"
		}
	}
	for _, word := range []string{"hadiah", "pemenang", "peserta", "syarat", "ketentuan", "unggahan", "komentar", "tebak", "lomba", "menangkan", "dapatkan", "bagikan", "berhadiah", "berdomisili", "wajib", "teman", "akun", "kirim", "pilih", "jawab", "ikuti", "unggah", "undian"} {
		if strings.Contains(text, normalize(word)) {
			return "indonesia"
		}
	}
	return "unknown"
}

type TaskFilters struct{ Effort, Region, Prize, Winners, Follows string }

func PrizeFilters() []Option {
	return []Option{{Value: "all", Name: "Semua"}, {Value: "lte-1m", Name: "≤ 1 jt"}, {Value: "1m-10m", Name: "> 1 jt & ≤ 10 jt"}, {Value: "gt-10m", Name: "> 10 jt"}}
}
func WinnerFilters() []Option {
	return []Option{{Value: "all", Name: "Semua"}, {Value: "1", Name: "1"}, {Value: "2-5", Name: "2–5"}, {Value: "6-10", Name: "6–10"}, {Value: "gt-10", Name: ">10"}}
}
func FollowFilters() []Option {
	return []Option{{Value: "all", Name: "Semua"}, {Value: "1", Name: "1"}, {Value: "2", Name: "2"}, {Value: "3-5", Name: "3–5"}, {Value: "gt-5", Name: ">5"}}
}
func knownFilter(value string, options []Option) string {
	for _, option := range options {
		if option.Value == value {
			return value
		}
	}
	return "all"
}

func ParseTaskFilters(q url.Values) TaskFilters {
	f := TaskFilters{Effort: "basic", Region: "all"}
	effort := q.Get("effort")
	if effort == "all" || effort == "ungrouped" {
		f.Effort = effort
	} else {
		for _, o := range TaskEfforts() {
			if o.Value != "" && o.Value == effort {
				f.Effort = effort
			}
		}
	}
	switch q.Get("region") {
	case "indonesia", "international", "unknown":
		f.Region = q.Get("region")
	}
	f.Prize = knownFilter(q.Get("prize"), PrizeFilters())
	f.Winners = knownFilter(q.Get("winners"), WinnerFilters())
	f.Follows = knownFilter(q.Get("follows"), FollowFilters())
	return f
}

func (f TaskFilters) Query() string {
	q := url.Values{"effort": {f.Effort}}
	if f.Region != "" && f.Region != "all" {
		q.Set("region", f.Region)
	}
	for key, value := range map[string]string{"prize": f.Prize, "winners": f.Winners, "follows": f.Follows} {
		if value != "" && value != "all" {
			q.Set(key, value)
		}
	}
	return "?" + q.Encode()
}
