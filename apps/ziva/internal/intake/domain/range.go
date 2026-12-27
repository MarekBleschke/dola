package domain

import (
	"fmt"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// MaxRangeDays is how many dates a range of intake days can cover.
const MaxRangeDays = 92

// DateRange returns every date from from to to, both included. The dates must
// be ones that ParseDate returned. It refuses, at to, a range that ends before it
// starts or covers more than MaxRangeDays dates.
func DateRange(from, to Date) ([]Date, *diagnostics.Report[string]) {
	first, _ := time.Parse(time.DateOnly, string(from))
	last, _ := time.Parse(time.DateOnly, string(to))
	report := &diagnostics.Report[string]{}
	// Counted in seconds: a time.Duration can't hold the longest ranges.
	count := (last.Unix()-first.Unix())/(24*60*60) + 1
	switch {
	case last.Before(first):
		report.Fail("to", fmt.Sprintf("The range ends before it starts: %s is earlier than %s.", to, from))
	case count > MaxRangeDays:
		report.Fail("to", fmt.Sprintf("A range covers at most %d days, and %s to %s is %d.", MaxRangeDays, from, to, count))
	}
	if report.HasErrors() {
		return nil, report
	}
	dates := make([]Date, count)
	for i := range dates {
		dates[i] = Date(first.AddDate(0, 0, i).Format(time.DateOnly))
	}
	return dates, report
}

// MissingCalories says whether an entry of the day lacks its calories, so that
// the day's totals are lower than what was eaten.
func (d Day) MissingCalories() bool {
	for _, group := range d.Groups {
		for _, entry := range group.Entries {
			if len(entry.Warnings()) > 0 {
				return true
			}
		}
	}
	return false
}
