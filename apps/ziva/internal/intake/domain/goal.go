package domain

import (
	"math"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// Week holds a goal for each weekday, Monday first.
type Week [7]Macros

// RegularGoal is the Daily goal of every date without a goal of its own, set
// in exactly one of its two ways.
type RegularGoal struct {
	SameEveryDay *Macros
	ByWeekday    *Week
}

// on returns the goal's values for date.
func (g RegularGoal) on(date Date) Macros {
	if g.ByWeekday != nil {
		return g.ByWeekday[date.weekday()]
	}
	return *g.SameEveryDay
}

// GoalVersion is a regular goal that applies from Start onward, until a later
// version starts.
type GoalVersion struct {
	Start Date
	Goal  RegularGoal
}

// GoalOn returns the regular goal in force on date: that of the version with
// the latest Start on or before it. Dates are YYYY-MM-DD, so they order as
// text. There is none before the first version.
func GoalOn(versions []GoalVersion, date Date) (Macros, bool) {
	var found *GoalVersion
	for i := range versions {
		v := &versions[i]
		if v.Start <= date && (found == nil || v.Start > found.Start) {
			found = v
		}
	}
	if found == nil {
		return Macros{}, false
	}
	return found.Goal.on(date), true
}

// WithGoal sets the day's goal, what remains of it and its status within
// tolerances. The goal is oneDay, the one set for its date alone, or without
// one the regular goal from versions.
func (d Day) WithGoal(versions []GoalVersion, oneDay *Macros, tolerances Tolerances) Day {
	goal, ok := GoalOn(versions, d.Date)
	if oneDay != nil {
		goal, ok = *oneDay, true
	}
	if !ok {
		return d
	}
	d.OneDayGoal = oneDay != nil
	remaining := Macros{
		Calories: goal.Calories - d.Totals.Calories,
		Protein:  goal.Protein - d.Totals.Protein,
		Carbs:    goal.Carbs - d.Totals.Carbs,
		Fat:      goal.Fat - d.Totals.Fat,
	}
	status := tolerances.Judge(d.Totals, goal)
	d.Goal, d.Remaining, d.Status = &goal, &remaining, &status
	return d
}

var weekdayLocations = [7]string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

// Validate reports a goal that isn't set in exactly one way, at goal, and
// every value that isn't a finite number of 0 or more.
// Locations are the way and the field, such as sameEveryDay.calories or
// byWeekday.tuesday.protein.
func (g RegularGoal) Validate() *diagnostics.Report[string] {
	report := &diagnostics.Report[string]{}
	if (g.SameEveryDay == nil) == (g.ByWeekday == nil) {
		report.Fail("goal", "Set one goal for every day, or one for each weekday.")
		return report
	}
	if g.SameEveryDay != nil {
		g.SameEveryDay.checkGoal(report, "sameEveryDay.")
	}
	if g.ByWeekday != nil {
		for i, goal := range g.ByWeekday {
			goal.checkGoal(report, "byWeekday."+weekdayLocations[i]+".")
		}
	}
	return report
}

// ValidateGoal reports every value of a one-day goal that isn't a finite number
// of 0 or more. Locations are the field names.
func (m Macros) ValidateGoal() *diagnostics.Report[string] {
	report := &diagnostics.Report[string]{}
	m.checkGoal(report, "")
	return report
}

func (m Macros) checkGoal(report *diagnostics.Report[string], prefix string) {
	for _, field := range []struct {
		location string
		value    float64
	}{{"calories", m.Calories}, {"protein", m.Protein}, {"carbs", m.Carbs}, {"fat", m.Fat}} {
		if math.IsNaN(field.value) || !countable(field.value) {
			report.Fail(prefix+field.location, "Enter 0 or more.")
		}
	}
}
