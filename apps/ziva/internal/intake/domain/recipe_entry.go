package domain

import (
	"math"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// CodeUnknownMacros warns of a recipe entry whose macros are unknown, which
// adds nothing to its day.
const CodeUnknownMacros = "unknown_macros"

// RecipeID names one of the user's recipes.
type RecipeID int64

// Recipe is a recipe as intake reads it, to copy into a recipe entry.
type Recipe struct {
	ID   RecipeID
	Name string
	// Macros are the recipe's effective macros per serving, nil when unknown.
	Macros *Macros
}

// RecipeEntry is some servings of a recipe. It holds a copy of the recipe's
// name and per-serving macros as they were when the entry was made, and only
// that copy counts: editing or deleting the recipe later never changes it.
type RecipeEntry struct {
	// RecipeID is a plain reference to the recipe it was copied from, 0 for
	// none. It is never used to recompute anything.
	RecipeID RecipeID
	Name     string
	// PerServing are the copied macros per serving, nil when they were unknown.
	PerServing *Macros
	Servings   float64
}

// NewRecipeEntry copies recipe into an entry of servings.
func NewRecipeEntry(recipe Recipe, servings float64) RecipeEntry {
	entry := RecipeEntry{RecipeID: recipe.ID, Name: recipe.Name, Servings: servings}
	if recipe.Macros != nil {
		copied := *recipe.Macros
		entry.PerServing = &copied
	}
	return entry
}

// WithServings returns the entry with other servings, counted from the same
// copy.
func (r RecipeEntry) WithServings(servings float64) RecipeEntry {
	r.Servings = servings
	return r
}

// Known says whether the copied macros are known.
func (r RecipeEntry) Known() bool {
	return r.PerServing != nil
}

// Macros are what the entry adds to its day: nothing when its macros are
// unknown.
func (r RecipeEntry) Macros() Macros {
	if r.PerServing == nil {
		return Macros{}
	}
	return Macros{
		Calories: r.PerServing.Calories * r.Servings,
		Protein:  r.PerServing.Protein * r.Servings,
		Carbs:    r.PerServing.Carbs * r.Servings,
		Fat:      r.PerServing.Fat * r.Servings,
	}
}

// Validate reports servings that aren't above 0.
func (r RecipeEntry) Validate() *diagnostics.Report[string] {
	report := &diagnostics.Report[string]{}
	if !(r.Servings > 0) || math.IsInf(r.Servings, 0) {
		report.Fail("servings", "Enter servings above 0.")
	}
	return report
}
