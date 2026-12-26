package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// A meal whose recipe has unknown macros adds nothing to the day or the plan,
// like a placeholder, and each such meal raises a warning.
func TestAssembleLeavesUnknownMacrosOutOfTheTotals(t *testing.T) {
	plan := testPlan(
		day("monday", meal("lunch", "chili"), meal("dinner", "mystery stew", withServings(2))),
		day("tuesday", meal("dinner", "mystery stew")),
	)

	view := assemble(plan,
		withMacros(testRecipe(t, "chili", 1, "100g beef"), domain.Macros{Calories: 400, Protein: 20}),
		withUnknownMacros(testRecipe(t, "mystery stew", 3, "1 stew")),
	)

	if want := (domain.Macros{Calories: 400, Protein: 20}); view.Summary.Days[0].Macros != want {
		t.Errorf("monday = %+v, want %+v", view.Summary.Days[0].Macros, want)
	}
	if view.Summary.Days[1].Macros != (domain.Macros{}) {
		t.Errorf("tuesday = %+v, want zero", view.Summary.Days[1].Macros)
	}
	if want := (domain.Macros{Calories: 200, Protein: 10}); view.Summary.AveragePerDay != want {
		t.Errorf("AveragePerDay = %+v, want %+v", view.Summary.AveragePerDay, want)
	}
	assertWarnings(t, view.Warnings, []domain.Warning{
		warning(domain.CodeUnknownMacros, recipeAt("mystery stew", 0, 1), "Mystery Stew has unknown macros, so it adds nothing to the totals"),
		warning(domain.CodeUnknownMacros, recipeAt("mystery stew", 1, 0), "Mystery Stew has unknown macros, so it adds nothing to the totals"),
	})
}

// The summary marks the meal, so it can show its macros as unknown, not 0.
func TestAssembleMarksMealsWithUnknownMacrosInTheSummary(t *testing.T) {
	plan := testPlan(day("monday", meal("lunch", "chili"), meal("dinner", "mystery stew")))

	view := assemble(plan,
		withMacros(testRecipe(t, "chili", 1, "100g beef"), domain.Macros{Calories: 400}),
		withUnknownMacros(testRecipe(t, "mystery stew", 3, "1 stew")),
	)

	meals := view.Summary.Days[0].Meals
	if meals[0].MacrosUnknown || meals[0].Macros.Calories != 400 {
		t.Errorf("chili = %+v, want 400 kcal, known", meals[0])
	}
	if !meals[1].MacrosUnknown || meals[1].Macros != (domain.Macros{}) || meals[1].Name != "Mystery Stew" {
		t.Errorf("stew = %+v, want unknown macros", meals[1])
	}
}

// Unknown macros don't change the prep guide or the grocery list.
func TestAssembleStillCooksAndShopsForRecipesWithUnknownMacros(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "mystery stew", withServings(2))))

	view := assemble(plan, withUnknownMacros(testRecipe(t, "mystery stew", 2, "300g beans")))

	if len(view.Guide.Recipes) != 1 || view.Guide.Recipes[0].Name != "Mystery Stew" {
		t.Errorf("Guide.Recipes = %+v, want the stew", view.Guide.Recipes)
	}
	if item := groceryItem(t, view, "beans"); item.Amount != 300 || item.Unit != "g" {
		t.Errorf("beans = %+v, want 300 g", item)
	}
}
