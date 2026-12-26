package domain_test

import (
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// guideNames lists the prep guide's recipes by name, in guide order.
func guideNames(view *domain.PlanView) []string {
	var names []string
	for _, r := range view.Guide.Recipes {
		names = append(names, r.Name)
	}
	return names
}

func TestAssembleGuideListsRecipesAToZWithoutACookOrder(t *testing.T) {
	plan := testPlan(day("monday",
		meal("dinner", "zebra"),
		meal("dinner", "mango"),
		meal("dinner", "apple"),
	))

	zebra := testRecipe(t, "zebra", 1, "100g cake")
	mango := testRecipe(t, "mango", 1, "100g cake")
	mango.Name = "mango" // case doesn't count: it still sorts between the others
	apple := testRecipe(t, "apple", 1, "100g cake")

	view := assemble(plan, zebra, mango, apple)

	if got, want := guideNames(view), []string{"Apple", "mango", "Zebra"}; !slices.Equal(got, want) {
		t.Errorf("guide order = %v, want %v", got, want)
	}
}

func TestAssembleGuideBreaksNameTiesByID(t *testing.T) {
	plan := testPlan(day("monday", meal("lunch", "first-chili"), meal("dinner", "second-chili")))

	view := assemble(plan,
		withName(testRecipe(t, "second-chili", 1, "1 bean"), "Chili"),
		withName(testRecipe(t, "first-chili", 1, "1 bean"), "Chili"),
	)

	got := []domain.RecipeID{view.Guide.Recipes[0].RecipeID, view.Guide.Recipes[1].RecipeID}
	if want := []domain.RecipeID{recipeID("first-chili"), recipeID("second-chili")}; !slices.Equal(got, want) {
		t.Errorf("guide ids = %v, want %v", got, want)
	}
}

func TestAssembleGuideFollowsCookOrderThenAToZ(t *testing.T) {
	plan := testPlan(day("monday",
		meal("breakfast", "apple"),
		meal("lunch", "mango"),
		meal("dinner", "zebra"),
		meal("snack", "kiwi"),
	))
	plan.CookOrder = []domain.RecipeID{recipeID("zebra"), recipeID("kiwi")}

	view := assemble(plan,
		testRecipe(t, "apple", 1, "1 fruit"),
		testRecipe(t, "kiwi", 1, "1 fruit"),
		testRecipe(t, "mango", 1, "1 fruit"),
		testRecipe(t, "zebra", 1, "1 fruit"),
	)

	if got, want := guideNames(view), []string{"Zebra", "Kiwi", "Apple", "Mango"}; !slices.Equal(got, want) {
		t.Errorf("guide order = %v, want %v", got, want)
	}
	var placed []bool
	for _, r := range view.Guide.Recipes {
		placed = append(placed, r.Placed)
	}
	if want := []bool{true, true, false, false}; !slices.Equal(placed, want) {
		t.Errorf("placed = %v, want %v", placed, want)
	}
}

// Saving a plan prunes its cook order, so a stale entry warns about nothing.
func TestAssembleGuideIgnoresCookOrderEntriesItCannotPlace(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "stew")))
	plan.CookOrder = []domain.RecipeID{recipeID("gone"), recipeID("unused"), recipeID("stew"), recipeID("stew")}

	view := assemble(plan,
		testRecipe(t, "stew", 1, "1 bean"),
		testRecipe(t, "unused", 1, "1 bean"),
	)

	if got, want := guideNames(view), []string{"Stew"}; !slices.Equal(got, want) {
		t.Errorf("guide order = %v, want %v", got, want)
	}
	assertWarnings(t, view.Warnings, nil)
}

func TestAssembleGuideLeavesOutRecipesThePlanDoesNotUse(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "stew")))

	view := assemble(plan, testRecipe(t, "stew", 1, "1 bean"), testRecipe(t, "unused", 1, "1 lentil"))

	if got, want := guideNames(view), []string{"Stew"}; !slices.Equal(got, want) {
		t.Errorf("guide order = %v, want %v", got, want)
	}
	if len(view.Groceries.Items) != 1 {
		t.Errorf("grocery items = %+v, want the bean only", view.Groceries.Items)
	}
}

// One guide row carries the recipe's total servings: ingredients are scaled to
// them, not to any one meal.
func TestAssembleGuideRowHoldsTheTotalServings(t *testing.T) {
	plan := testPlan(
		day("monday", meal("dinner", "chili", withServings(2))),
		day("tuesday", meal("dinner", "chili", withServings(4))),
	)

	view := assemble(plan,
		withDescription(testRecipe(t, "chili", 4, "400g beef", "2 onions"), "Brown the beef."),
	)

	if len(view.Guide.Recipes) != 1 {
		t.Fatalf("guide = %+v, want one row", view.Guide.Recipes)
	}
	row := view.Guide.Recipes[0]
	if row.TotalServings != 6 || row.ServingCount != 4 {
		t.Errorf("servings = %v of %v, want 6 of 4", row.TotalServings, row.ServingCount)
	}
	want := []domain.Ingredient{{Name: "beef", Amount: 600, Unit: "g"}, {Name: "onions", Amount: 3}}
	if !slices.Equal(row.Ingredients, want) {
		t.Errorf("Ingredients = %+v, want %+v", row.Ingredients, want)
	}
	if row.Description != "Brown the beef." {
		t.Errorf("Description = %q, want the recipe's description", row.Description)
	}
}

func TestAssembleGuideListsARecipeWithoutADescription(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "stew")))

	view := assemble(plan, testRecipe(t, "stew", 1, "1 bean"))

	if got, want := guideNames(view), []string{"Stew"}; !slices.Equal(got, want) {
		t.Errorf("guide order = %v, want %v", got, want)
	}
}

func TestAssembleGuideFlagsLeftovers(t *testing.T) {
	tests := []struct {
		name     string
		servings float64
		want     bool
	}{
		{name: "the serving count", servings: 4, want: false},
		{name: "twice the serving count", servings: 8, want: false},
		{name: "less than the serving count", servings: 3, want: true},
		{name: "a fraction past the serving count", servings: 4.5, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := testPlan(day("monday", meal("dinner", "chili", withServings(tt.servings))))

			view := assemble(plan, testRecipe(t, "chili", 4, "500g beef"))

			if got := view.Guide.Recipes[0].Leftovers; got != tt.want {
				t.Errorf("Leftovers = %v, want %v", got, tt.want)
			}
		})
	}
}

// 0.1 + 2.7 + 0.2 adds up to 3.0000000000000004 in floating point, which is
// three servings to anyone planning it.
func TestAssembleDoesNotCountRoundingErrorsAsLeftovers(t *testing.T) {
	plan := testPlan(day("monday",
		meal("breakfast", "chili", withServings(0.1)),
		meal("lunch", "chili", withServings(2.7)),
		meal("dinner", "chili", withServings(0.2)),
	))

	view := assemble(plan, testRecipe(t, "chili", 1, "500g beef"))

	if view.Guide.Recipes[0].Leftovers {
		t.Error("Leftovers = true, want false")
	}
	assertWarnings(t, view.Warnings, nil)
}

// A recipe's serving count can be a fraction too. 0.1 + 0.2 is 0.30000000000000004
// and 0.3 / 0.1 is 2.9999999999999996, so neither lands exactly on a multiple.
func TestAssembleFlagsLeftoversForAFractionalServingCount(t *testing.T) {
	tests := []struct {
		name         string
		servingCount float64
		mealServings []float64
		want         bool
	}{
		{name: "the recipe's own count", servingCount: 1.5, mealServings: []float64{1.5}},
		{name: "a multiple", servingCount: 2.5, mealServings: []float64{5}},
		{name: "a multiple over two meals", servingCount: 1.5, mealServings: []float64{1, 3.5}},
		{name: "not a multiple", servingCount: 2.5, mealServings: []float64{3}, want: true},
		{name: "a sum with rounding error", servingCount: 0.3, mealServings: []float64{0.1, 0.2}},
		{name: "a quotient with rounding error", servingCount: 0.1, mealServings: []float64{0.3}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var meals []domain.Meal
			for _, servings := range tt.mealServings {
				meals = append(meals, meal("dinner", "chili", withServings(servings)))
			}

			view := assemble(testPlan(day("monday", meals...)), testRecipe(t, "chili", tt.servingCount, "500g beef"))

			if got := view.Guide.Recipes[0].Leftovers; got != tt.want {
				t.Errorf("Leftovers = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAssembleLeftoversWarningShowsAFractionalServingCount(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "chili", withServings(3))))

	view := assemble(plan, testRecipe(t, "chili", 2.5, "500g beef"))

	assertWarnings(t, view.Warnings, []domain.Warning{
		warning(domain.CodeLeftovers, recipeAt("chili", 0, 0), "Chili: total servings (3) is not a multiple of the recipe's servings (2.5)"),
	})
}

// 0.7 + 0.1 + 0.3 adds up to 1.0999999999999999, which no one wants to read.
func TestAssembleLeftoversWarningShowsTotalServingsReadably(t *testing.T) {
	plan := testPlan(day("monday",
		meal("breakfast", "chili", withServings(0.7)),
		meal("lunch", "chili", withServings(0.1)),
		meal("dinner", "chili", withServings(0.3)),
	))

	view := assemble(plan, testRecipe(t, "chili", 1, "500g beef"))

	assertWarnings(t, view.Warnings, []domain.Warning{
		warning(domain.CodeLeftovers, recipeAt("chili", 0, 0), "Chili: total servings (1.1) is not a multiple of the recipe's servings (1)"),
	})
}
