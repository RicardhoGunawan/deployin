package cron

import (
	"testing"
	"time"
)

func TestMatches(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// 2026-12-04 is a Friday.
	cases := []struct {
		expr string
		when string
		want bool
	}{
		{"* * * * *", "2026-12-04 10:07", true},
		{"*/5 * * * *", "2026-12-04 10:10", true},
		{"*/5 * * * *", "2026-12-04 10:07", false},
		{"0 3 * * *", "2026-12-04 03:00", true},
		{"0 3 * * *", "2026-12-04 04:00", false},
		{"30 9 * * 1-5", "2026-12-04 09:30", true},
		{"30 9 * * 1-5", "2026-12-05 09:30", false},
		{"0 0 * * 7", "2026-12-06 00:00", true},
		{"0 0 1,15 * *", "2026-12-15 00:00", true},
		{"0 0 1 * 5", "2026-12-04 00:00", true}, // either day field
		{"10-30/10 * * * *", "2026-12-04 10:20", true},
		{"10-30/10 * * * *", "2026-12-04 10:40", false},
		{"0 12 * 6 *", "2026-12-04 12:00", false},
	}
	for _, c := range cases {
		s, err := Parse(c.expr)
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		if got := s.Matches(at(c.when)); got != c.want {
			t.Errorf("%s at %s: got %v, want %v", c.expr, c.when, got, c.want)
		}
	}

	for _, bad := range []string{"* * * *", "60 * * * *", "* * 0 * *", "*/0 * * * *", "5-1 * * * *", "a * * * *", "* * * * 8"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
}
