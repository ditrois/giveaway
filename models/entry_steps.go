package models

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type EntryPart struct {
	Text string
	URL  string
}

var entryToken = regexp.MustCompile(`(?i:https?://|www\.)[^\s<>"']+|@[\pL\pN_][\pL\pM\pN_.-]*`)

func (g Giveaway) EntryParts() []EntryPart {
	var prefix string
	switch g.Platform {
	case "instagram":
		prefix = "https://www.instagram.com/"
	case "tiktok":
		prefix = "https://www.tiktok.com/@"
	case "facebook":
		prefix = "https://www.facebook.com/"
	case "youtube":
		prefix = "https://www.youtube.com/@"
	case "x":
		prefix = "https://x.com/"
	}
	if prefix == "" {
		return []EntryPart{{Text: g.EntrySteps}}
	}

	text := g.EntrySteps
	var parts []EntryPart
	start := 0
	for _, match := range entryToken.FindAllStringIndex(text, -1) {
		i, j := match[0], match[1]
		if text[i] != '@' || embeddedMention(text, i) {
			continue
		}
		mention := strings.TrimRight(text[i:j], ".-")
		if start < i {
			parts = append(parts, EntryPart{Text: text[start:i]})
		}
		parts = append(parts, EntryPart{Text: mention, URL: prefix + url.PathEscape(mention[1:])})
		start = i + len(mention)
	}
	if start < len(text) {
		parts = append(parts, EntryPart{Text: text[start:]})
	}
	return parts
}

func embeddedMention(text string, i int) bool {
	if i == 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || strings.ContainsRune("_-.+@/", r)
}
