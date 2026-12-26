package domain

import (
	"math"
	"strings"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// EntryID identifies an intake entry. Ids of removed entries are never reused.
type EntryID int64

// Entry is an intake entry: one thing eaten on a date, in a meal type. It
// never moves to another date.
type Entry struct {
	ID         EntryID
	Date       Date
	MealTypeID MealTypeID
	// Calorie holds what was typed for a calorie entry. It is unused when Food
	// or Recipe is set.
	Calorie CalorieEntry
	// Food is set for a food entry, and nil otherwise.
	Food *FoodEntry
	// Recipe is set for a recipe entry, and nil otherwise.
	Recipe *RecipeEntry
	// PlanName is the name of the plan the entry was copied from, as it was
	// then, or "" when it wasn't copied from a plan.
	PlanName string
}

// EntryKind says what an entry was made from. Its values are stored and sent
// as they are.
type EntryKind string

const (
	// KindCalorie is a calorie entry, typed by hand.
	KindCalorie EntryKind = "calorie"
	// KindFood is a food entry: a food in some amount.
	KindFood EntryKind = "food"
	// KindRecipe is a recipe entry: a recipe in some servings.
	KindRecipe EntryKind = "recipe"
)

// Kind is the one place that tells the kinds of entry apart: a food entry when
// Food is set, a recipe entry when Recipe is, else a calorie entry.
func (e Entry) Kind() EntryKind {
	switch {
	case e.Food != nil:
		return KindFood
	case e.Recipe != nil:
		return KindRecipe
	}
	return KindCalorie
}

// Macros are what the entry adds to its day.
func (e Entry) Macros() Macros {
	switch e.Kind() {
	case KindFood:
		return e.Food.Macros()
	case KindRecipe:
		return e.Recipe.Macros()
	}
	return e.Calorie.Macros()
}

// Name is the entry's name: the copied food or recipe name, or the name typed.
func (e Entry) Name() string {
	switch e.Kind() {
	case KindFood:
		return e.Food.Name
	case KindRecipe:
		return e.Recipe.Name
	}
	return e.Calorie.Name
}

// CodeUnknownKcal warns of a calorie entry with no kcal yet, such as a copied
// placeholder, which adds nothing to its day.
const CodeUnknownKcal = "unknown_kcal"

// Warnings name what makes the entry's macros untrustworthy: a recipe entry
// whose macros are unknown, or a calorie entry with no kcal yet. Either adds
// nothing to its day.
func (e Entry) Warnings() []diagnostics.Diagnostic[string] {
	report := &diagnostics.Report[string]{}
	switch e.Kind() {
	case KindRecipe:
		if !e.Recipe.Known() {
			report.Warn(CodeUnknownMacros, "macros", e.Recipe.Name+" has unknown macros, so it adds nothing. Type its kcal by hand.")
		}
	case KindCalorie:
		if e.Calorie.Calories == nil {
			report.Warn(CodeUnknownKcal, "calories", e.Calorie.Name+" has no kcal yet, so it adds nothing. Type its kcal.")
		}
	}
	return report.Warnings()
}

// TypedByHand turns a recipe entry with unknown macros into the calorie entry
// typed for it, keeping its id, date and meal type. It is false for any other
// entry.
func (e Entry) TypedByHand(typed CalorieEntry) (Entry, bool) {
	if e.Kind() != KindRecipe || e.Recipe.Known() {
		return Entry{}, false
	}
	return Entry{ID: e.ID, Date: e.Date, MealTypeID: e.MealTypeID, PlanName: e.PlanName, Calorie: typed}, true
}

// CalorieEntry is an entry typed by hand: a name and kcal, and maybe protein,
// carbs and fat. Each of those three is nil when it wasn't given. Calories are
// nil only while unknown, as for a placeholder copied from a plan: typing an
// entry by hand needs them.
type CalorieEntry struct {
	Name     string
	Calories *float64
	Protein  *float64
	Carbs    *float64
	Fat      *float64
}

// Macros counts a missing value as 0, so unknown kcal add nothing.
func (c CalorieEntry) Macros() Macros {
	return Macros{Calories: orZero(c.Calories), Protein: orZero(c.Protein), Carbs: orZero(c.Carbs), Fat: orZero(c.Fat)}
}

func orZero(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

// Tidied returns the entry with the space around its name removed.
func (c CalorieEntry) Tidied() CalorieEntry {
	c.Name = strings.TrimSpace(c.Name)
	return c
}

// Validate reports every problem that stops the entry being saved. Locations
// are the entry's field names.
func (c CalorieEntry) Validate() *diagnostics.Report[string] {
	report := &diagnostics.Report[string]{}
	if strings.TrimSpace(c.Name) == "" {
		report.Fail("name", "Enter a name.")
	}
	if c.Calories == nil || !countable(*c.Calories) {
		report.Fail("calories", "Enter 0 or more.")
	}
	for _, optional := range []struct {
		location string
		value    *float64
	}{{"protein", c.Protein}, {"carbs", c.Carbs}, {"fat", c.Fat}} {
		if optional.value != nil && !countable(*optional.value) {
			report.Fail(optional.location, "Enter 0 or more.")
		}
	}
	return report
}

// countable is a finite amount of 0 or more.
func countable(value float64) bool {
	return value >= 0 && !math.IsInf(value, 0)
}
