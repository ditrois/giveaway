package models

import (
	"net/url"
	"strconv"
)

const PageSize = 24

type PageLink struct {
	Number  int
	URL     string
	Current bool
}

type Pagination struct {
	Label, Previous, Next string
	Current, Pages        int
	First, Last, Total    int
	Links                 []PageLink
}

// NewPagination clamps stale page numbers after filtering or moving records.
// The caller supplies the URL builder so each list can preserve its own filters.
func NewPagination(label string, requested, total int, link func(int) string) Pagination {
	p := Pagination{Label: label, Total: total, Pages: (total + PageSize - 1) / PageSize}
	p.Current = ClampPage(requested, total)
	if total == 0 {
		return p
	}
	p.First, p.Last = p.Offset()+1, min(p.Offset()+PageSize, total)
	if p.Current > 1 {
		p.Previous = link(p.Current - 1)
	}
	if p.Current < p.Pages {
		p.Next = link(p.Current + 1)
	}
	last := 0
	for _, i := range []int{1, p.Current - 1, p.Current, p.Current + 1, p.Pages} {
		if i <= last || i > p.Pages {
			continue
		}
		if last > 0 && i > last+1 {
			p.Links = append(p.Links, PageLink{})
		}
		p.Links = append(p.Links, PageLink{Number: i, URL: link(i), Current: i == p.Current})
		last = i
	}
	return p
}

func (p Pagination) Offset() int { return (p.Current - 1) * PageSize }

func ClampPage(requested, total int) int {
	return min(max(1, requested), max(1, (total+PageSize-1)/PageSize))
}

func PageNumber(q url.Values, key string) int {
	n, _ := strconv.Atoi(q.Get(key))
	return max(1, n)
}

func SetPage(q url.Values, key string, page int) {
	if page > 1 {
		q.Set(key, strconv.Itoa(page))
	} else {
		q.Del(key)
	}
}

func PageURL(path string, q url.Values, key string, page int) string {
	values := make(url.Values, len(q)+1)
	for k, v := range q {
		values[k] = v
	}
	SetPage(values, key, page)
	if len(values) == 0 {
		return path
	}
	return path + "?" + values.Encode()
}

func PageItems[T any](items []T, p Pagination) []T {
	return items[p.Offset():p.Last]
}
