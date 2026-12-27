// Package domain holds intake's pure types and functions. It does no I/O, and
// it knows nothing of meal prep: meal types arrive as plain values.
package domain

import (
	"fmt"
	"time"
)

// Date is a calendar date as YYYY-MM-DD, without a time zone: the date the
// device chose.
type Date string

// ParseDate reads a calendar date written as YYYY-MM-DD, refusing dates that
// don't exist.
func ParseDate(text string) (Date, error) {
	parsed, err := time.Parse(time.DateOnly, text)
	if err != nil || parsed.Format(time.DateOnly) != text {
		return "", fmt.Errorf("%q is not a date written as YYYY-MM-DD", text)
	}
	return Date(text), nil
}

// weekday counts from 0 for Monday to 6 for Sunday. The date must be one that
// ParseDate returned.
func (d Date) weekday() int {
	parsed, _ := time.Parse(time.DateOnly, string(d))
	return (int(parsed.Weekday()) + 6) % 7
}

// MealTypeID identifies one of ziva's shared meal types.
type MealTypeID int64

// MealType is one of ziva's shared meal types, which group an intake day.
type MealType struct {
	ID   MealTypeID
	Name string
}

// Macros are calories (kcal) and protein, carbs and fat (g).
type Macros struct {
	Calories float64
	Protein  float64
	Carbs    float64
	Fat      float64
}

func (m Macros) add(other Macros) Macros {
	return Macros{
		Calories: m.Calories + other.Calories,
		Protein:  m.Protein + other.Protein,
		Carbs:    m.Carbs + other.Carbs,
		Fat:      m.Fat + other.Fat,
	}
}

// Group is one meal type of an intake day: its entries in the order they were
// added, and what they add up to.
type Group struct {
	MealType MealType
	// Entries is never nil.
	Entries []Entry
	Totals  Macros
}

// Day is an intake day: a group for every meal type, in the meal types' order,
// and the day's totals.
type Day struct {
	Date   Date
	Groups []Group
	Totals Macros
	// Goal is the Daily goal in force on the date, nil before any goal.
	Goal *Macros
	// OneDayGoal says Goal was set for this date alone.
	OneDayGoal bool
	// Remaining is Goal minus Totals, negative where the day is over. It is nil
	// exactly when Goal is.
	Remaining *Macros
	// Status says where Totals are against the goal ranges around Goal. It is
	// nil exactly when Goal is.
	Status *GoalStatus
}

// AssembleDay groups a date's entries by meal type, in the order of
// mealTypes, and totals each group and the day. Entries keep their order
// within a group. An entry of a meal type not in mealTypes is left out.
func AssembleDay(date Date, mealTypes []MealType, entries []Entry) Day {
	day := Day{Date: date, Groups: make([]Group, 0, len(mealTypes))}
	for _, mealType := range mealTypes {
		group := Group{MealType: mealType, Entries: []Entry{}}
		for _, entry := range entries {
			if entry.MealTypeID != mealType.ID {
				continue
			}
			group.Entries = append(group.Entries, entry)
			group.Totals = group.Totals.add(entry.Macros())
		}
		day.Totals = day.Totals.add(group.Totals)
		day.Groups = append(day.Groups, group)
	}
	return day
}
