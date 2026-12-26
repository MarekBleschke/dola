package domain

import (
	"slices"
	"strings"
	"time"
)

const (
	ErrMonth Invalid = "Invalid month"
	ErrYear  Invalid = "Year must be at least 0001"
)

// CheckMonth refuses a month in year 0, which can be written but never happened.
func CheckMonth(month string) error {
	if !hasYear(month) {
		return ErrYear
	}
	return nil
}

// ParseMonth returns the first day of a month, or refuses one that never happened.
func ParseMonth(month string) (time.Time, error) {
	first, err := time.Parse("2006-01", month)
	if err != nil || !hasYear(month) {
		return time.Time{}, ErrMonth
	}
	return first, nil
}

// monthBefore returns the month before one that ParseMonth accepts.
func monthBefore(month string) string {
	first, _ := ParseMonth(month)
	return first.AddDate(0, -1, 0).Format("2006-01")
}

func hasYear(month string) bool {
	return !strings.HasPrefix(month, "0000-")
}

// forever is after every month. It ends what has no end.
const forever = "9999-13"

// FinishedMonths are the months that the owner has finished.
type FinishedMonths []string

// Has reports whether a month is finished.
func (f FinishedMonths) Has(month string) bool {
	return slices.Contains(f, month)
}

// CheckOpen refuses a change to what a finished month recorded.
func (f FinishedMonths) CheckOpen(month string) error {
	if f.Has(month) {
		return f.refusal()
	}
	return nil
}

// CheckBalances refuses a change that moves a balance in month. Each month's balance builds
// on the one before, so neither it nor a later month may be finished.
func (f FinishedMonths) CheckBalances(month string) error {
	if f.anyIn(month, forever) {
		return f.refusal()
	}
	return nil
}

// refusal names the only finished month that can be reopened: the latest.
func (f FinishedMonths) refusal() error { return Refused{Reason: MonthFinished, Month: slices.Max(f)} }

// anyIn reports whether a month from from on, and before until, is finished.
func (f FinishedMonths) anyIn(from, until string) bool {
	return slices.ContainsFunc(f, func(month string) bool { return month >= from && month < until })
}

// openBefore returns the earliest open month between the first finished one and month, or
// nil. Months before the first finished one don't have to be finished.
func (f FinishedMonths) openBefore(month string) *string {
	if len(f) == 0 {
		return nil
	}
	first, _ := ParseMonth(slices.Min(f))
	for at := first; at.Format("2006-01") < month; at = at.AddDate(0, 1, 0) {
		if name := at.Format("2006-01"); !f.Has(name) {
			return &name
		}
	}
	return nil
}

// finishedAfter returns the latest finished month when it is after month, or nil.
func (f FinishedMonths) finishedAfter(month string) *string {
	if len(f) == 0 || slices.Max(f) <= month {
		return nil
	}
	return new(slices.Max(f))
}
