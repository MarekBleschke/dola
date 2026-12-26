package domain

import "time"

// PlanID names one of the user's plans.
type PlanID int64

// Plan is a plan as intake reads it, to copy into intake entries: its name and
// its days in order. A plan carries no dates.
type Plan struct {
	ID   PlanID
	Name string
	Days []PlanDay
}

// PlanDay is one day of a plan, with its meals in order.
type PlanDay struct {
	Label string
	Meals []PlanMeal
}

// PlanMeal is a meal of a plan day: some servings of a recipe, or a
// placeholder when Recipe is nil.
type PlanMeal struct {
	MealTypeID MealTypeID
	// Recipe is the meal's recipe with its macros per serving as they are now.
	Recipe          *Recipe
	PlaceholderName string
	Servings        float64
}

// AddDays returns the calendar date days after d.
func (d Date) AddDays(days int) Date {
	// The date is read as midnight UTC, which has no clock changes to move it.
	parsed, err := time.Parse(time.DateOnly, string(d))
	if err != nil {
		return d
	}
	return Date(parsed.AddDate(0, 0, days).Format(time.DateOnly))
}

// CopyPlanDay makes an entry on date for each meal of the plan's day at index,
// in the meal's meal type and carrying the plan name: a recipe meal becomes a
// recipe entry of its servings, and a placeholder a calorie entry of its name
// with no calories. It is false when the plan has no day at index. The entries
// are new: adding them puts them after what is already on date.
func CopyPlanDay(plan Plan, index int, date Date) ([]Entry, bool) {
	if index < 0 || index >= len(plan.Days) {
		return nil, false
	}
	entries := make([]Entry, 0, len(plan.Days[index].Meals))
	for _, meal := range plan.Days[index].Meals {
		entry := Entry{Date: date, MealTypeID: meal.MealTypeID, PlanName: plan.Name}
		if meal.Recipe != nil {
			copied := NewRecipeEntry(*meal.Recipe, meal.Servings)
			entry.Recipe = &copied
		} else {
			entry.Calorie = CalorieEntry{Name: meal.PlaceholderName}
		}
		entries = append(entries, entry)
	}
	return entries, true
}

// CopyPlan copies every day of the plan onto consecutive dates: its first day
// onto start, the next onto the day after, and so on.
func CopyPlan(plan Plan, start Date) []Entry {
	entries := []Entry{}
	for index := range plan.Days {
		copied, _ := CopyPlanDay(plan, index, start.AddDays(index))
		entries = append(entries, copied...)
	}
	return entries
}
