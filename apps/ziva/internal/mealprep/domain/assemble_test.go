package domain_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

func TestAssembleBuildsEverySection(t *testing.T) {
	plan := testPlan(
		day("monday",
			meal("breakfast", "porridge", withServings(2)),
			meal("dinner", "chili", withServings(4)),
		),
		day("tuesday", meal("lunch", "curry", withServings(2))),
	)

	view := assemble(plan,
		testRecipe(t, "porridge", 2, "200g oats", "1 lemon"),
		withDescription(testRecipe(t, "chili", 4, "400g beef"), "- Chop vegetables"),
		withDescription(testRecipe(t, "curry", 2, "300g chicken"), "- Dice onions"),
	)

	if len(view.Guide.Recipes) != 3 {
		t.Errorf("len(Guide.Recipes) = %d, want 3", len(view.Guide.Recipes))
	}
	if len(view.Groceries.Items) != 4 {
		t.Errorf("len(Groceries.Items) = %d, want 4", len(view.Groceries.Items))
	}
	if len(view.Summary.Days) != 2 {
		t.Errorf("len(Days) = %d, want 2", len(view.Summary.Days))
	}
}

func TestAssembleSumsServingsAcrossMeals(t *testing.T) {
	plan := testPlan(
		day("monday", meal("dinner", "multi-meal-recipe", withServings(2))),
		day("wednesday", meal("dinner", "multi-meal-recipe", withServings(4))),
	)

	view := assemble(plan, testRecipe(t, "multi-meal-recipe", 4, "200g ingredient1"))

	if len(view.Guide.Recipes) != 1 {
		t.Fatalf("len(Guide.Recipes) = %d, want 1", len(view.Guide.Recipes))
	}
	if got := view.Guide.Recipes[0].TotalServings; got != 6.0 {
		t.Errorf("TotalServings = %v, want 6.0 (2 + 4)", got)
	}
}

func TestAssembleHandlesFractionalServings(t *testing.T) {
	plan := testPlan(
		day("monday", meal("dinner", "fractional-recipe", withServings(1.25))),
		day("tuesday", meal("dinner", "fractional-recipe", withServings(1.25))),
		day("wednesday", meal("dinner", "fractional-recipe", withServings(1.25))),
		day("thursday", meal("dinner", "fractional-recipe", withServings(2.25))),
	)

	view := assemble(plan, testRecipe(t, "fractional-recipe", 4, "400g ingredient1"))

	if got := view.Guide.Recipes[0].TotalServings; got != 6.0 {
		t.Errorf("TotalServings = %v, want 6.0 (1.25 + 1.25 + 1.25 + 2.25)", got)
	}
	// 400g * 6/4 = 600g
	if got := groceryItem(t, view, "ingredient1").Amount; got != 600 {
		t.Errorf("ingredient1 amount = %v, want 600", got)
	}
}

func TestAssembleGuideRowHasIDAndName(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "pasta-carbonara", withServings(2))))

	view := assemble(plan, testRecipe(t, "pasta-carbonara", 4, "200g spaghetti"))

	entry := view.Guide.Recipes[0]
	if entry.RecipeID != recipeID("pasta-carbonara") {
		t.Errorf("RecipeID = %d, want %d", entry.RecipeID, recipeID("pasta-carbonara"))
	}
	if entry.Name != "Pasta Carbonara" {
		t.Errorf("Name = %q, want %q", entry.Name, "Pasta Carbonara")
	}
}

// A recipe keeps its identity when renamed: meals follow the id, not the name.
func TestAssembleFollowsARenamedRecipe(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "chili")))
	renamed := testRecipe(t, "chili", 1, "500g beef")
	renamed.Name = "Five-alarm Chili"

	view := assemble(plan, renamed)

	assertWarnings(t, view.Warnings, nil)
	if got := view.Summary.Days[0].Meals[0].Name; got != "Five-alarm Chili" {
		t.Errorf("meal recipe name = %q, want the new name", got)
	}
}

func TestAssemblePreservesPlanDayOrder(t *testing.T) {
	plan := testPlan(
		day("tuesday", meal("dinner", "recipe-a", withServings(2))),
		day("monday", meal("dinner", "recipe-b", withServings(2))),
	)

	view := assemble(plan,
		testRecipe(t, "recipe-a", 2, "100g rice"),
		testRecipe(t, "recipe-b", 2, "200g rice"),
	)

	if len(view.Summary.Days) != 2 {
		t.Fatalf("len(Days) = %d, want 2", len(view.Summary.Days))
	}
	if view.Summary.Days[0].Label != "tuesday" || view.Summary.Days[1].Label != "monday" {
		t.Errorf("days = %q, %q; want tuesday, monday (plan order)", view.Summary.Days[0].Label, view.Summary.Days[1].Label)
	}
}

func TestAssembleKeepsRepeatingDaysSeparate(t *testing.T) {
	plan := testPlan(
		day("saturday", meal("breakfast", "breakfast", withServings(2))),
		day("monday", meal("lunch", "lunch", withServings(2))),
		day("saturday", meal("lunch", "lunch", withServings(2))),
	)

	view := assemble(plan,
		withMacros(testRecipe(t, "breakfast", 2, "200g oatmeal"), domain.Macros{Calories: 150}),
		withMacros(testRecipe(t, "lunch", 2, "300g chicken"), domain.Macros{Calories: 220}),
	)

	if len(view.Summary.Days) != 3 {
		t.Fatalf("len(Days) = %d, want 3", len(view.Summary.Days))
	}
	wantDays := []string{"saturday", "monday", "saturday"}
	wantTypes := []string{"breakfast", "lunch", "lunch"}
	wantCalories := []float64{300, 440, 440} // 2 servings * 150, 2 * 220, 2 * 220
	for i, d := range view.Summary.Days {
		if d.Label != wantDays[i] {
			t.Errorf("Days[%d].Label = %q, want %q", i, d.Label, wantDays[i])
		}
		if len(d.Meals) != 1 || d.Meals[0].MealType != wantTypes[i] {
			t.Errorf("Days[%d] meals = %+v, want one %s", i, d.Meals, wantTypes[i])
		}
		if d.Macros.Calories != wantCalories[i] {
			t.Errorf("Days[%d] calories = %v, want %v", i, d.Macros.Calories, wantCalories[i])
		}
	}
}

func TestAssembleWarnsAboutLeftovers(t *testing.T) {
	tests := []struct {
		name   string
		plan   *domain.Plan
		recipe func(t *testing.T) domain.Recipe
		want   []domain.Warning
	}{
		{
			name:   "total that is not a multiple warns with the exact text",
			plan:   testPlan(day("monday", meal("dinner", "chili", withServings(3)))),
			recipe: func(t *testing.T) domain.Recipe { return testRecipe(t, "chili", 4, "500g beef") },
			want: []domain.Warning{
				warning(domain.CodeLeftovers, recipeAt("chili", 0, 0), "Chili: total servings (3) is not a multiple of the recipe's servings (4)"),
			},
		},
		{
			name: "total that is a multiple does not warn",
			plan: testPlan(
				day("monday", meal("dinner", "chili", withServings(4))),
				day("tuesday", meal("dinner", "chili", withServings(4))),
			),
			recipe: func(t *testing.T) domain.Recipe { return testRecipe(t, "chili", 4, "500g beef") },
			want:   nil,
		},
		{
			name: "fractional servings that add up to a multiple do not warn",
			plan: testPlan(
				day("monday", meal("dinner", "chili", withServings(1.5))),
				day("tuesday", meal("dinner", "chili", withServings(1.5))),
			),
			recipe: func(t *testing.T) domain.Recipe { return testRecipe(t, "chili", 3, "500g beef") },
			want:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			view := assemble(tt.plan, tt.recipe(t))

			assertWarnings(t, view.Warnings, tt.want)
		})
	}
}

// A leftovers warning points at the first meal that uses the recipe.
func TestAssembleLocatesLeftoversAtTheRecipesFirstMeal(t *testing.T) {
	plan := testPlan(
		day("monday", placeholder("dinner", "Soup"), meal("lunch", "oats")),
		day("tuesday", meal("lunch", "oats"), meal("dinner", "chili", withServings(1))),
		day("wednesday", meal("dinner", "chili", withServings(2))),
	)

	view := assemble(plan, testRecipe(t, "oats", 1, "50g oats"), testRecipe(t, "chili", 4, "500g beef"))

	assertWarnings(t, view.Warnings, []domain.Warning{
		warning(domain.CodePlaceholderMeal, mealAt(0, 0), `placeholder meal "Soup" has no recipe`),
		warning(domain.CodeLeftovers, recipeAt("chili", 1, 1), "Chili: total servings (3) is not a multiple of the recipe's servings (4)"),
	})
}

// A unit-case clash points at the ingredient that broke the spelling in use.
func TestAssembleLocatesAUnitCaseClashAtItsIngredient(t *testing.T) {
	plan := testPlan(
		day("monday", meal("lunch", "soup")),
		day("tuesday", placeholder("lunch", "Ghost"), meal("dinner", "stew")),
	)

	view := assemble(plan,
		testRecipe(t, "soup", 1, "100g beans"),
		testRecipe(t, "stew", 1, "1 onion", "100G beans"),
	)

	got := view.Warnings[len(view.Warnings)-1]
	if got.Code != domain.CodeUnitCaseClash || !strings.Contains(got.Message, "beans") {
		t.Errorf("warning = %+v, want a unit_case_clash on beans", got)
	}
	want := domain.Location{
		RecipeID:   domain.Some(recipeID("stew")),
		Day:        domain.Some(1),
		Meal:       domain.Some(1),
		Ingredient: domain.Some(1),
	}
	if got.Location != want {
		t.Errorf("Location = %+v, want %+v", got.Location, want)
	}
}

// Warnings come in a fixed order: placeholders, leftovers, unit-case clashes.
func TestAssembleOrdersWarnings(t *testing.T) {
	plan := testPlan(day("monday",
		placeholder("lunch", "Ghost"),
		meal("dinner", "b-stew", withServings(1)),
		meal("snack", "a-soup", withServings(1)),
	))

	view := assemble(plan,
		testRecipe(t, "b-stew", 2, "100g beans"),
		testRecipe(t, "a-soup", 2, "100G beans"),
	)

	var got []diagnostics.Code
	for _, w := range view.Warnings {
		got = append(got, w.Code)
	}
	want := []diagnostics.Code{domain.CodePlaceholderMeal, domain.CodeLeftovers, domain.CodeLeftovers, domain.CodeUnitCaseClash}
	if !slices.Equal(got, want) {
		t.Errorf("warning codes = %v, want %v", got, want)
	}
}
