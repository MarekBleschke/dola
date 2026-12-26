package domain_test

import (
	"math"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// oats are per 100 g, with a spoon portion.
var oatFood = domain.Food{
	ID: 1, Name: "Oats", Basis: domain.BasisGrams,
	Macros:   domain.Macros{Calories: 380, Protein: 13, Carbs: 60, Fat: 7},
	Portions: []domain.Portion{{Name: "łyżka", Amount: 10}},
}

// milk is per 100 ml, with no portions.
var milkFood = domain.Food{
	ID: 2, Name: "Milk", Basis: domain.BasisMillilitres,
	Macros:   domain.Macros{Calories: 50, Protein: 3.4, Carbs: 4.8, Fat: 2},
	Portions: []domain.Portion{},
}

// linked links the recipe's ingredient at index to food.
func linked(r domain.Recipe, index int, food domain.Food) domain.Recipe {
	ingredients := append([]domain.Ingredient(nil), r.Ingredients...)
	ingredients[index].Food = &food
	r.Ingredients = ingredients
	return r
}

func assertMacros(t *testing.T, got, want domain.Macros) {
	t.Helper()
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if !near(got.Calories, want.Calories) || !near(got.Protein, want.Protein) || !near(got.Carbs, want.Carbs) || !near(got.Fat, want.Fat) {
		t.Errorf("macros = %+v, want %+v", got, want)
	}
}

func TestComputedMacrosAddUpCountedIngredientsPerServing(t *testing.T) {
	recipe := withUnknownMacros(testRecipe(t, "porridge", 2, "200g oats", "500ml milk", "1pinch salt"))
	recipe = linked(linked(recipe, 0, oatFood), 1, milkFood)

	computed := recipe.Computed()

	// 2 × oats (760 kcal) + 5 × milk (250 kcal), over 2 servings.
	assertMacros(t, computed.Macros, domain.Macros{Calories: 505, Protein: 21.5, Carbs: 72, Fat: 12})
	if computed.Counted != 2 || computed.Total != 3 {
		t.Errorf("counted %d of %d, want 2 of 3", computed.Counted, computed.Total)
	}
	if len(computed.Warnings) != 0 {
		t.Errorf("warnings = %+v, want none: unlinked salt is left out quietly", computed.Warnings)
	}
	if got, known := recipe.Macros(); !known || got != computed.Macros {
		t.Errorf("Macros() = %+v, %v; want the computed macros", got, known)
	}
}

func TestKilogramsAndLitresCountInTheirBaseUnit(t *testing.T) {
	recipe := withUnknownMacros(testRecipe(t, "porridge", 1, "0.1kg oats", "0.2L milk", "0.1l milk"))
	recipe = linked(linked(linked(recipe, 0, oatFood), 1, milkFood), 2, milkFood)

	assertMacros(t, recipe.Computed().Macros, domain.Macros{Calories: 380 + 150, Protein: 13 + 10.2, Carbs: 60 + 14.4, Fat: 7 + 6})
}

func TestPortionsCountByTheirAmountIgnoringCase(t *testing.T) {
	recipe := withUnknownMacros(testRecipe(t, "porridge", 1, "3ŁYŻKA oats"))
	recipe = linked(recipe, 0, oatFood)

	computed := recipe.Computed()

	assertMacros(t, computed.Macros, domain.Macros{Calories: 114, Protein: 3.9, Carbs: 18, Fat: 2.1})
	if computed.Counted != 1 {
		t.Errorf("counted %d, want 1", computed.Counted)
	}
}

// There is no g↔ml conversion: ml of a food per 100 g isn't counted, and says so.
func TestAUnitThatDoesNotConvertIsLeftOutWithAWarning(t *testing.T) {
	recipe := withUnknownMacros(testRecipe(t, "porridge", 1, "100g oats", "200ml oats", "100g milk", "2 oats"))
	for i, food := range []domain.Food{oatFood, oatFood, milkFood, oatFood} {
		recipe = linked(recipe, i, food)
	}

	computed := recipe.Computed()

	assertMacros(t, computed.Macros, oatFood.Macros)
	if computed.Counted != 1 || computed.Total != 4 {
		t.Errorf("counted %d of %d, want 1 of 4", computed.Counted, computed.Total)
	}
	want := []struct{ location, message string }{
		{"ingredients[1]", "Oats is per 100 g and has no portion called ml, so this ingredient isn't counted."},
		{"ingredients[2]", "Milk is per 100 ml and has no portion called g, so this ingredient isn't counted."},
		{"ingredients[3]", "Give a unit of g or a portion of Oats to count this ingredient."},
	}
	if len(computed.Warnings) != len(want) {
		t.Fatalf("warnings = %+v, want %d", computed.Warnings, len(want))
	}
	for i, w := range want {
		got := computed.Warnings[i]
		if got.Code != domain.CodeUncountedIngredient || got.Location != w.location || got.Message != w.message {
			t.Errorf("warning %d = %+v, want %s at %s", i, got, w.message, w.location)
		}
	}
}

func TestNothingCountedLeavesComputedMacrosUnknown(t *testing.T) {
	recipe := withUnknownMacros(testRecipe(t, "porridge", 1, "200ml oats", "1pinch salt"))
	recipe = linked(recipe, 0, oatFood)

	computed := recipe.Computed()

	if computed.Known() || computed.Counted != 0 || computed.Total != 2 {
		t.Errorf("computed = %+v, want unknown, 0 of 2", computed)
	}
	if got, known := recipe.Macros(); known || got != (domain.Macros{}) {
		t.Errorf("Macros() = %+v, %v; want unknown", got, known)
	}
}

// The override wins over computed macros, which are still worked out beside it.
func TestTheOverrideTakesPrecedenceOverComputedMacros(t *testing.T) {
	override := domain.Macros{Calories: 300, Protein: 10, Carbs: 50, Fat: 5}
	recipe := linked(withMacros(testRecipe(t, "porridge", 1, "100g oats"), override), 0, oatFood)

	if got, known := recipe.Macros(); !known || got != override {
		t.Errorf("Macros() = %+v, %v; want the override", got, known)
	}
	if computed := recipe.Computed(); !computed.Known() || computed.Macros != oatFood.Macros {
		t.Errorf("Computed() = %+v, want the oats' macros", computed)
	}
}

// Plans use the effective macros, so a recipe without an override counts with
// its computed macros, and links don't change what the grocery list buys.
func TestPlansUseComputedMacrosAndShopByIngredientName(t *testing.T) {
	plan := testPlan(day("monday", meal("breakfast", "porridge", withServings(2))))
	recipe := linked(withUnknownMacros(testRecipe(t, "porridge", 1, "100g oats")), 0, oatFood)

	view := assemble(plan, recipe)

	assertMacros(t, view.Summary.Days[0].Macros, oatFood.Macros.Scale(2))
	if len(view.Warnings) != 0 {
		t.Errorf("warnings = %+v, want none", view.Warnings)
	}
	if item := groceryItem(t, view, "oats"); item.Amount != 200 || item.Unit != "g" {
		t.Errorf("oats = %+v, want 200 g of oats", item)
	}
}
