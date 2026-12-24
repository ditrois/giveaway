package models

import (
	"regexp"
	"strconv"
	"strings"
)

// Explicit estimates take precedence. Legacy text is used only when its amount
// and scope are unambiguous; incomplete prize bundles and foreign currencies
// remain unknown rather than being silently classified as cheap prizes.
var prizeAmount = regexp.MustCompile(`^(?:total\s+)?(?:sekitar\s+)?(?:rp\s*)?([0-9]+|[0-9]{1,3}(?:\.[0-9]{3})+)(?:\s*(total|per pemenang))?$`)

func TotalPrizeIDR(explicit *int64, value string, winners *int64) *int64 {
	if explicit != nil {
		return explicit
	}
	m := prizeAmount.FindStringSubmatch(strings.ToLower(strings.TrimSpace(value)))
	if m == nil {
		return nil
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ".", ""), 10, 64)
	if err != nil || n <= 0 || n > MaxPrizeIDR {
		return nil
	}
	if m[2] == "per pemenang" {
		if winners == nil || *winners <= 0 || *winners > MaxPrizeIDR/n {
			return nil
		}
		n *= *winners
	}
	return &n
}

const MaxPrizeIDR int64 = 9_000_000_000_000_000

var (
	followWord   = regexp.MustCompile(`(?i)\b(?:follow|ikuti)\b`)
	followAction = regexp.MustCompile(`(?i)\b(?:like|tag|mention|komentar|comment|repost|share|save|simpan|bagikan|jawab|tulis|unggah|beli|subscribe)\b`)
	followHandle = regexp.MustCompile(`@[a-zA-Z0-9_]+(?:\.[a-zA-Z0-9_]+)*`)
	followJoin   = regexp.MustCompile(`(?i)\b(?:akun|instagram|ig|dan|serta|wajib)\b|[\s,:;&.!()+-]+`)
)

// Count only a single explicit Instagram follow instruction. Generic sponsor
// lists, optional follows and multi-platform requirements need a recorded count.
// Mentions in comment/tag instructions are deliberately outside this clause.
func RequiredFollows(explicit *int64, steps string) *int64 {
	if explicit != nil {
		return explicit
	}
	matches := followWord.FindAllStringIndex(steps, -1)
	if len(matches) != 1 {
		return nil
	}
	before := strings.ToLower(steps[:matches[0][0]])
	for _, word := range []string{"opsional", "optional", "tambahan", "boleh", "peluang"} {
		if strings.Contains(before, word) {
			return nil
		}
	}
	clause := steps[matches[0][1]:]
	if end := followAction.FindStringIndex(clause); end != nil {
		clause = clause[:end[0]]
	}
	if rest := followJoin.ReplaceAllString(followHandle.ReplaceAllString(clause, ""), ""); rest != "" {
		return nil
	}
	unique := make(map[string]bool)
	for _, handle := range followHandle.FindAllString(clause, -1) {
		unique[strings.ToLower(handle)] = true
	}
	if len(unique) == 0 {
		return nil
	}
	n := int64(len(unique))
	return &n
}

func PrizeBucket(n *int64) string {
	if n == nil || *n <= 0 {
		return ""
	}
	if *n <= 1_000_000 {
		return "lte-1m"
	}
	if *n <= 10_000_000 {
		return "1m-10m"
	}
	return "gt-10m"
}

func WinnerBucket(n *int64) string {
	if n == nil || *n <= 0 {
		return ""
	}
	switch {
	case *n == 1:
		return "1"
	case *n <= 5:
		return "2-5"
	case *n <= 10:
		return "6-10"
	default:
		return "gt-10"
	}
}

func FollowBucket(n *int64) string {
	if n == nil || *n <= 0 {
		return ""
	}
	switch {
	case *n == 1:
		return "1"
	case *n == 2:
		return "2"
	case *n <= 5:
		return "3-5"
	default:
		return "gt-5"
	}
}
