// Package cron matches five-field cron expressions (minute hour day-of-month month day-of-week).
package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule holds the allowed values of each field.
type Schedule struct {
	fields         [5]map[int]bool
	domAny, dowAny bool
}

var bounds = [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}

// Parse accepts *, numbers, ranges (1-5), lists (1,15) and steps (*/5, 10-30/10).
// shortcut: no month/weekday names or L; add them if users ask.
func Parse(expression string) (Schedule, error) {
	parts := strings.Fields(expression)
	if len(parts) != 5 {
		return Schedule{}, fmt.Errorf("a cron expression needs five fields, such as */5 * * * *")
	}

	var s Schedule
	for i, part := range parts {
		values, err := parseField(part, bounds[i][0], bounds[i][1])
		if err != nil {
			return Schedule{}, fmt.Errorf("field %d (%q): %w", i+1, part, err)
		}
		s.fields[i] = values
	}
	if s.fields[4][7] {
		s.fields[4][0] = true
	}
	s.domAny, s.dowAny = parts[2] == "*", parts[4] == "*"

	return s, nil
}

func parseField(field string, lo, hi int) (map[int]bool, error) {
	values := map[int]bool{}
	for item := range strings.SplitSeq(field, ",") {
		rangePart, stepPart, hasStep := strings.Cut(item, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepPart)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("bad step %q", stepPart)
			}
			step = n
		}

		start, end := lo, hi
		if rangePart != "*" {
			a, b, isRange := strings.Cut(rangePart, "-")
			var err error
			if start, err = strconv.Atoi(a); err != nil {
				return nil, fmt.Errorf("bad value %q", a)
			}
			end = start
			if isRange {
				if end, err = strconv.Atoi(b); err != nil {
					return nil, fmt.Errorf("bad value %q", b)
				}
			} else if hasStep {
				end = hi
			}
		}
		if start < lo || end > hi || start > end {
			return nil, fmt.Errorf("values must be between %d and %d", lo, hi)
		}
		for v := start; v <= end; v += step {
			values[v] = true
		}
	}

	return values, nil
}

// Matches reports whether the schedule is due in t's minute. Like cron, when both day fields are restricted,
// either one matching is enough.
func (s Schedule) Matches(t time.Time) bool {
	if !s.fields[0][t.Minute()] || !s.fields[1][t.Hour()] || !s.fields[3][int(t.Month())] {
		return false
	}
	dom, dow := s.fields[2][t.Day()], s.fields[4][int(t.Weekday())]
	switch {
	case s.domAny && s.dowAny:
		return true
	case s.domAny:
		return dow
	case s.dowAny:
		return dom
	default:
		return dom || dow
	}
}
