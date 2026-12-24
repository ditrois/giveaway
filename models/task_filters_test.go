package models

import "testing"

func TestTaskRegion(t *testing.T) {
	for _, tc := range []struct{ region, want string }{
		{"Khusus Indonesia", "indonesia"}, {"WNI, domisili Jakarta", "indonesia"},
		{"Indonesia (cek ketentuan akun)", "indonesia"}, {"Bali", "indonesia"},
		{"Worldwide", "international"}, {"Indonesia dan Malaysia", "international"},
		{"Global, termasuk Indonesia", "international"}, {"US / United States only", "international"},
		{"Non-Indonesia", "international"}, {"Kecuali Indonesia", "international"},
		{"", "unknown"}, {"Cek cakupan pada penyelenggara", "unknown"},
	} {
		if got := TaskRegion(tc.region); got != tc.want {
			t.Errorf("TaskRegion(%q) = %q; want %q", tc.region, got, tc.want)
		}
	}
}
