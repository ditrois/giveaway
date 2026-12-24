package models

import (
	"net/url"
	"testing"
)

func number(n int64) *int64 { return &n }

func TestTaskMetricBoundaries(t *testing.T) {
	for _, tc := range []struct {
		n                       int64
		prize, winners, follows string
	}{
		{0, "", "", ""}, {1, "lte-1m", "1", "1"}, {2, "lte-1m", "2-5", "2"},
		{3, "lte-1m", "2-5", "3-5"}, {5, "lte-1m", "2-5", "3-5"},
		{6, "lte-1m", "6-10", "gt-5"}, {10, "lte-1m", "6-10", "gt-5"}, {11, "lte-1m", "gt-10", "gt-5"},
		{1_000_000, "lte-1m", "gt-10", "gt-5"}, {1_000_001, "1m-10m", "gt-10", "gt-5"},
		{10_000_000, "1m-10m", "gt-10", "gt-5"}, {10_000_001, "gt-10m", "gt-10", "gt-5"},
	} {
		if got := PrizeBucket(&tc.n); got != tc.prize {
			t.Errorf("prize %d: %s", tc.n, got)
		}
		if got := WinnerBucket(&tc.n); got != tc.winners {
			t.Errorf("winners %d: %s", tc.n, got)
		}
		if got := FollowBucket(&tc.n); got != tc.follows {
			t.Errorf("follows %d: %s", tc.n, got)
		}
	}
	if PrizeBucket(nil) != "" || WinnerBucket(nil) != "" || FollowBucket(nil) != "" {
		t.Fatal("unknown values must not enter a numeric bucket")
	}
}

func TestPrizeEstimateScope(t *testing.T) {
	for _, tc := range []struct {
		text    string
		winners *int64
		want    *int64
	}{
		{"1500000", nil, number(1500000)}, {"Total Rp1.000.000", nil, number(1000000)},
		{"Rp500.000 total", nil, number(500000)}, {"Sekitar Rp21.000.000", nil, number(21000000)},
		{"Rp300.000 per pemenang", number(6), number(1800000)}, {"Rp300.000 per pemenang", nil, nil},
		{"Total voucer Rp1.500.000, ditambah produk yang nilainya tidak disebutkan", nil, nil},
		{"USD 100", nil, nil}, {"Lebih dari Rp22.000.000", nil, nil}, {"Rp500.000–Rp1.000.000", nil, nil},
		{"9000000000000000 per pemenang", number(2), nil}, {"0", nil, nil}, {"Tidak disebutkan", nil, nil},
	} {
		got := TotalPrizeIDR(nil, tc.text, tc.winners)
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Errorf("%q: got %v want %v", tc.text, got, tc.want)
		}
	}
	if got := TotalPrizeIDR(number(2000000), "Rp500.000", nil); *got != 2000000 {
		t.Fatal("explicit total did not override legacy text")
	}
}

func TestRequiredFollowCountExcludesTagsAndAmbiguity(t *testing.T) {
	for _, tc := range []struct {
		text string
		want *int64
	}{
		{"Follow @brand.id, like dan save; tag 3 teman @friend1 @friend2 @friend3", number(1)},
		{"Wajib follow akun Instagram @alpha dan @beta, komentar jawaban dan mention 5 teman.", number(2)},
		{"Follow @alpha, @beta, @ALPHA. Tag 3 teman.", number(2)},
		{"Follow @a @b @c @d @e @f. Like dan share.", number(6)},
		{"Follow semua akun sponsor yang ditandai, tag 3 teman.", nil},
		{"Follow @a. Follow @b", nil}, {"Follow Instagram dan TikTok @brand", nil},
		{"Follow @a dan akun sponsor, like.", nil}, {"Opsional: follow @a, like.", nil},
		{"Follow @a (opsional), tag teman.", nil}, {"Tag @a @b @c", nil},
		{"Follow @a atau @b, komentar.", nil}, {"Follow @a bila ingin peluang tambahan", nil},
	} {
		got := RequiredFollows(nil, tc.text)
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Errorf("%q: got %v want %v", tc.text, got, tc.want)
		}
	}
	if got := RequiredFollows(number(0), "Follow @a"); *got != 0 {
		t.Fatal("explicit zero must override inferred count")
	}
}

func TestTaskMetricQueryValidationAndRoundTrip(t *testing.T) {
	q := url.Values{"effort": {"story"}, "region": {"indonesia"}, "prize": {"1m-10m"}, "winners": {"6-10"}, "follows": {"3-5"}, "page": {"2"}}
	f := ParseTaskFilters(q)
	parsed, err := url.ParseQuery(f.Query()[1:])
	if err != nil {
		t.Fatal(err)
	}
	if ParseTaskFilters(parsed) != f {
		t.Fatal("filter round trip lost selections")
	}
	if parsed.Has("page") {
		t.Fatal("tab query must reset pagination")
	}
	f = ParseTaskFilters(url.Values{"prize": {"bogus"}, "winners": {"gt-5"}, "follows": {"-1"}})
	if f.Prize != "all" || f.Winners != "all" || f.Follows != "all" {
		t.Fatal("invalid ranges were accepted")
	}
	if got := (TaskFilters{Effort: "basic", Region: "all"}).Query(); got != "?effort=basic" {
		t.Fatal("legacy query changed:", got)
	}
}
