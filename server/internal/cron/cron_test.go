package cron

import (
	"testing"
	"time"
)

func TestParseAndNext(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	base := time.Date(2026, 11, 30, 8, 30, 0, 0, loc) // Monday

	cases := []struct {
		expr string
		want time.Time
	}{
		{"0 9 * * *", time.Date(2026, 11, 30, 9, 0, 0, 0, loc)},
		{"*/15 * * * *", time.Date(2026, 11, 30, 8, 45, 0, 0, loc)},
		{"0 8 * * 1-5", time.Date(2026, 12, 1, 8, 0, 0, 0, loc)},
		{"0 9 * * 6,0", time.Date(2026, 12, 5, 9, 0, 0, 0, loc)},
		{"@daily", time.Date(2026, 12, 1, 0, 0, 0, 0, loc)},
		{"30 8 30 11 *", time.Date(2027, 11, 30, 8, 30, 0, 0, loc)},
	}
	for _, tc := range cases {
		sp, err := Parse(tc.expr)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.expr, err)
		}
		got, err := sp.Next(base)
		if err != nil {
			t.Fatalf("Next(%q): %v", tc.expr, err)
		}
		if !got.Equal(tc.want) {
			t.Fatalf("Next(%q) = %v, want %v", tc.expr, got, tc.want)
		}
	}

	if _, err := Parse("bad"); err == nil {
		t.Fatal("expected error for invalid expr")
	}
	if _, err := Parse("60 * * * *"); err == nil {
		t.Fatal("expected error for out of range minute")
	}
}
