package models

import (
	"net/url"
	"strings"
	"unicode"
)

// TaskRegion classifies the recorded eligibility, not the organizer's location.
// Unclear or missing eligibility stays unclassified rather than implying eligibility.
func TaskRegion(region string) string {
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
	if has("indonesia", "indonesian", "warga negara indonesia", "wni", "jakarta", "bali", "jawa", "sumatra", "sumatera", "sulawesi", "kalimantan", "papua", "yogyakarta", "surabaya", "bandung", "denpasar", "gianyar") {
		return "indonesia"
	}
	return "unknown"
}

type TaskFilters struct{ Effort, Region string }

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
	return f
}

func (f TaskFilters) Query() string {
	q := url.Values{"effort": {f.Effort}}
	if f.Region != "all" {
		q.Set("region", f.Region)
	}
	return "?" + q.Encode()
}
