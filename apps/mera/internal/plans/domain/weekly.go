package domain

import (
	"slices"
	"time"
)

// Weekday names a day of the week, such as "monday".
type Weekday string

var weekdays = map[Weekday]time.Weekday{
	"monday": time.Monday, "tuesday": time.Tuesday, "wednesday": time.Wednesday, "thursday": time.Thursday,
	"friday": time.Friday, "saturday": time.Saturday, "sunday": time.Sunday,
}

// WeeklySchedule is how a weekly opłata is paid: the same amount on every such weekday of
// its months.
type WeeklySchedule struct {
	Weekday     Weekday
	AmountGrosz int64
	// Months has at least one, each once.
	Months []time.Month
}

// checked returns the schedule with its months in calendar order, or refuses it.
func (w WeeklySchedule) checked() (WeeklySchedule, error) {
	if _, ok := weekdays[w.Weekday]; !ok {
		return w, ErrBillWeekday
	}
	if len(w.Months) == 0 {
		return w, ErrBillCost
	}
	w.Months = slices.Sorted(slices.Values(w.Months))
	if len(slices.Compact(slices.Clone(w.Months))) != len(w.Months) {
		return w, ErrBillMonthRepeats
	}
	return w, nil
}

// chargeIn returns the charge in the month that starts on first and how many payments it adds
// up, or nil for both when the opłata isn't paid in that month.
func (w WeeklySchedule) chargeIn(first time.Time) (chargeGrosz *int64, payments *int) {
	if !slices.Contains(w.Months, first.Month()) {
		return nil, nil
	}
	count := (daysIn(first)-firstOn(first, w.Weekday))/7 + 1
	return new(w.AmountGrosz * int64(count)), &count
}

// firstOn returns the first day of the month starting on first that falls on the weekday.
func firstOn(first time.Time, weekday Weekday) int {
	return (int(weekdays[weekday])-int(first.Weekday())+7)%7 + 1
}

func daysIn(first time.Time) int {
	return first.AddDate(0, 1, -1).Day()
}

func firstOf(year int, month time.Month) time.Time {
	return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
}
