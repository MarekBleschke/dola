package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestAssembleWarnsAboutEachPlaceholderAtItsMeal(t *testing.T) {
	plan := testPlan(
		day("monday", meal("lunch", "oats"), placeholder("dinner", "Soup")),
		day("tuesday", placeholder("dinner", "Soup")),
	)

	view := assemble(plan, testRecipe(t, "oats", 1, "50g oats"))

	assertWarnings(t, view.Warnings, []domain.Warning{
		warning(domain.CodePlaceholderMeal, mealAt(0, 1), `placeholder meal "Soup" has no recipe`),
		warning(domain.CodePlaceholderMeal, mealAt(1, 0), `placeholder meal "Soup" has no recipe`),
	})
}

func TestAssembleLeavesPlaceholdersOutOfGuideAndGroceries(t *testing.T) {
	plan := testPlan(day("monday",
		meal("lunch", "oats", withServings(2)),
		placeholder("dinner", "Soup", withServings(3)),
	))

	view := assemble(plan, testRecipe(t, "oats", 2, "100g oats"))

	if len(view.Guide.Recipes) != 1 || view.Guide.Recipes[0].Name != "Oats" || view.Guide.Recipes[0].TotalServings != 2 {
		t.Errorf("Guide.Recipes = %+v, want only oats with total servings 2", view.Guide.Recipes)
	}
	if len(view.Groceries.Items) != 1 || view.Groceries.Items[0].Name != "oats" {
		t.Errorf("Groceries = %+v, want only oats", view.Groceries.Items)
	}
}

// A placeholder stays visible where it sits in the day, with zero macros.
func TestAssembleShowsPlaceholdersInTheSummary(t *testing.T) {
	plan := testPlan(day("monday",
		placeholder("lunch", "Soup", withServings(2)),
		meal("dinner", "chili"),
	))

	view := assemble(plan, withMacros(testRecipe(t, "chili", 1, "100g beef"), domain.Macros{Calories: 300}))

	meals := view.Summary.Days[0].Meals
	if len(meals) != 2 {
		t.Fatalf("meals = %+v, want 2", meals)
	}
	soup := meals[0]
	if soup.RecipeID != nil || soup.Name != "Soup" || soup.MealType != "lunch" || soup.Servings != 2 || soup.Macros != (domain.Macros{}) {
		t.Errorf("placeholder = %+v, want Soup at lunch, 2 servings, no recipe or macros", soup)
	}
	chili := meals[1]
	if chili.RecipeID == nil || *chili.RecipeID != recipeID("chili") || chili.Name != "Chili" {
		t.Errorf("recipe meal = %+v, want the chili", chili)
	}
	if got := view.Summary.Days[0].Macros.Calories; got != 300 {
		t.Errorf("day calories = %v, want 300", got)
	}
}

func TestAssembleKeepsDaysWithoutARecipe(t *testing.T) {
	plan := testPlan(
		day("monday", placeholder("dinner", "Soup")),
		day("tuesday"),
		day("wednesday", meal("dinner", "chili")),
	)

	view := assemble(plan, testRecipe(t, "chili", 1, "100g beef"))

	if len(view.Summary.Days) != 3 {
		t.Fatalf("days = %+v, want all 3", view.Summary.Days)
	}
	for i, want := range []string{"monday", "tuesday", "wednesday"} {
		if got := view.Summary.Days[i].Label; got != want {
			t.Errorf("Days[%d].Label = %q, want %q", i, got, want)
		}
	}
}

// Every day counts toward the average, and a placeholder counts as 0.
func TestAssembleAveragesMacrosOverEveryDay(t *testing.T) {
	plan := testPlan(
		day("monday", meal("dinner", "chili", withServings(2))),
		day("tuesday", placeholder("dinner", "Soup")),
		day("wednesday"),
		day("thursday", meal("dinner", "chili")),
	)

	view := assemble(plan, withMacros(testRecipe(t, "chili", 1, "100g beef"), domain.Macros{Calories: 400, Protein: 20}))

	// 800 + 0 + 0 + 400 over 4 days; 40 + 0 + 0 + 20 over 4 days.
	if want := (domain.Macros{Calories: 300, Protein: 15}); view.Summary.AveragePerDay != want {
		t.Errorf("AveragePerDay = %+v, want %+v", view.Summary.AveragePerDay, want)
	}
}

func TestAssembleAverageOfAPlanWithoutDaysIsZero(t *testing.T) {
	view := assemble(testPlan())

	if view.Summary.AveragePerDay != (domain.Macros{}) {
		t.Errorf("AveragePerDay = %+v, want zero", view.Summary.AveragePerDay)
	}
}

// Deleting a recipe turns its meals into placeholders, so a meal should never
// outlive its recipe. If one does it still can't reach groceries or macros.
func TestAssembleTreatsAMealWithAnUnknownRecipeAsAPlaceholder(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "deleted")))

	view := assemble(plan)

	assertWarnings(t, view.Warnings, []domain.Warning{
		warning(domain.CodePlaceholderMeal, mealAt(0, 0), `placeholder meal "" has no recipe`),
	})
	if len(view.Guide.Recipes) != 0 || len(view.Groceries.Items) != 0 {
		t.Errorf("view = %+v, want an empty guide and grocery list", view)
	}
	if got := view.Summary.Days[0].Meals[0]; got.RecipeID != nil || got.Macros != (domain.Macros{}) {
		t.Errorf("meal = %+v, want no recipe and no macros", got)
	}
}
