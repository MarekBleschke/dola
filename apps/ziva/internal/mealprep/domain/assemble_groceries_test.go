package domain_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// groceriesOf assembles a plan that makes each recipe once, so ingredient
// amounts reach the grocery list as the recipe states them.
func groceriesOf(recipes ...domain.Recipe) ([]domain.GroceryItem, []domain.Warning) {
	var meals []domain.Meal
	for _, recipe := range recipes {
		id := recipe.ID
		meals = append(meals, domain.Meal{MealType: "dinner", RecipeID: &id, Servings: recipe.Servings})
	}
	view := assemble(testPlan(day("monday", meals...)), recipes...)
	return view.Groceries.Items, view.Warnings
}

// share is the share of the fixture recipe with the given name and key.
func share(key, name string, amount float64, unit string) domain.RecipeShare {
	return domain.RecipeShare{RecipeID: recipeID(key), RecipeName: name, Amount: amount, Unit: unit}
}

// assertItem fails the test unless item has the total and shares given.
func assertItem(t *testing.T, item domain.GroceryItem, amount float64, unit string, shares ...domain.RecipeShare) {
	t.Helper()
	if item.Amount != amount || item.Unit != unit {
		t.Errorf("%s: total = %v %q, want %v %q", item.Name, item.Amount, item.Unit, amount, unit)
	}
	if !slices.Equal(item.Recipes, shares) {
		t.Errorf("%s: Recipes = %+v, want %+v", item.Name, item.Recipes, shares)
	}
}

// onlyItem fails the test unless there is exactly one grocery item.
func onlyItem(t *testing.T, items []domain.GroceryItem) domain.GroceryItem {
	t.Helper()
	if len(items) != 1 {
		t.Fatalf("got %d grocery items, want 1: %+v", len(items), items)
	}
	return items[0]
}

// Each grocery item lists the recipes that need it A-Z, each with its own share.
func TestAssembleAttributesGroceriesToRecipesAToZ(t *testing.T) {
	plan := testPlan(
		day("monday", meal("dinner", "recipe-a", withServings(2))),
		day("tuesday", meal("dinner", "recipe-b", withServings(2))),
	)

	// Deliberately given out of order: the shares must not depend on it.
	view := assemble(plan,
		testRecipe(t, "recipe-b", 2, "100g spaghetti"),
		testRecipe(t, "recipe-a", 2, "200g spaghetti"),
	)

	assertItem(t, onlyItem(t, view.Groceries.Items), 300, "g",
		share("recipe-a", "Recipe A", 200, "g"),
		share("recipe-b", "Recipe B", 100, "g"),
	)
}

func TestAssembleOrdersSharesByRecipeNameIgnoringCase(t *testing.T) {
	// Byte order would put the capital letter first.
	items, _ := groceriesOf(
		testRecipe(t, "zucchini-bake", 1, "100g rice"),
		withName(testRecipe(t, "apple-rice", 1, "100g rice"), "apple rice"),
	)

	assertItem(t, onlyItem(t, items), 200, "g",
		share("apple-rice", "apple rice", 100, "g"),
		share("zucchini-bake", "Zucchini Bake", 100, "g"),
	)
}

// Two recipes may share a name. Grocery attribution must follow the id, or
// ingredients are credited to the wrong recipe.
func TestAssembleAttributesGroceriesPerRecipeWhenNamesCollide(t *testing.T) {
	plan := testPlan(day("monday",
		meal("lunch", "lunch-chili"),
		meal("dinner", "dinner-chili"),
	))

	view := assemble(plan,
		withName(testRecipe(t, "lunch-chili", 1, "200g tofu"), "Chili"),
		withName(testRecipe(t, "dinner-chili", 1, "200g ground beef"), "Chili"),
	)

	for item, want := range map[string]domain.RecipeID{"ground beef": recipeID("dinner-chili"), "tofu": recipeID("lunch-chili")} {
		got := groceryItem(t, view, item)
		if len(got.Recipes) != 1 || got.Recipes[0].RecipeID != want {
			t.Errorf("%q attributed to %+v, want recipe %d", item, got.Recipes, want)
		}
	}
}

// Shares of recipes with the same name keep a stable order, by id.
func TestAssembleOrdersSharesOfSameNamedRecipesByID(t *testing.T) {
	first, second := recipeID("first-tofu-chili"), recipeID("second-tofu-chili")

	items, _ := groceriesOf(
		withName(testRecipe(t, "second-tofu-chili", 1, "200g tofu"), "Chili"),
		withName(testRecipe(t, "first-tofu-chili", 1, "100g tofu"), "Chili"),
	)

	assertItem(t, onlyItem(t, items), 300, "g",
		domain.RecipeShare{RecipeID: first, RecipeName: "Chili", Amount: 100, Unit: "g"},
		domain.RecipeShare{RecipeID: second, RecipeName: "Chili", Amount: 200, Unit: "g"},
	)
}

func TestAssembleMergesIngredientNamesIgnoringCaseAndSurroundingSpace(t *testing.T) {
	spaced := testRecipe(t, "dressing", 1)
	spaced.Ingredients = []domain.Ingredient{{Name: "  Olive Oil  ", Amount: 30, Unit: "ml"}}

	items, _ := groceriesOf(spaced, testRecipe(t, "salad", 1, "20ml olive oil"))

	item := onlyItem(t, items)
	if item.Name != "olive oil" {
		t.Errorf("Name = %q, want %q", item.Name, "olive oil")
	}
	assertItem(t, item, 50, "ml", share("dressing", "Dressing", 30, "ml"), share("salad", "Salad", 20, "ml"))
}

func TestAssembleListsOneRecipeOncePerGroceryItem(t *testing.T) {
	items, _ := groceriesOf(testRecipe(t, "sauce", 1, "200g tomato", "100g tomato"))

	assertItem(t, onlyItem(t, items), 300, "g", share("sauce", "Sauce", 300, "g"))
}

func TestAssembleMergesAmountsWithoutAUnit(t *testing.T) {
	items, _ := groceriesOf(testRecipe(t, "soup", 1, "1 carrot"), testRecipe(t, "stew", 1, "3 carrot"))

	assertItem(t, onlyItem(t, items), 4, "", share("soup", "Soup", 1, ""), share("stew", "Stew", 3, ""))
}

func TestAssembleKeepsUnrelatedUnitsAsSeparateItems(t *testing.T) {
	items, warnings := groceriesOf(testRecipe(t, "curry", 1, "3 garlic", "1tbsp garlic", "2tsp garlic", "5g garlic"))

	var units []string
	for _, item := range items {
		units = append(units, item.Unit)
	}
	if want := []string{"", "g", "tbsp", "tsp"}; !slices.Equal(units, want) {
		t.Errorf("units = %q, want %q", units, want)
	}
	assertWarnings(t, warnings, nil)
}

func TestAssembleSortsGroceryItemsAToZ(t *testing.T) {
	items, _ := groceriesOf(testRecipe(t, "fruit-salad", 1, "2 Zucchini", "3 apple", "1 Banana"))

	var names []string
	for _, item := range items {
		names = append(names, item.Name)
	}
	if want := []string{"apple", "banana", "zucchini"}; !slices.Equal(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
}

func TestAssembleOfAPlanWithoutMealsHasNoGroceries(t *testing.T) {
	view := assemble(testPlan(day("monday")))

	if len(view.Groceries.Items) != 0 {
		t.Errorf("items = %+v, want none", view.Groceries.Items)
	}
}

func TestAssembleConvertsUnitsWhenMerging(t *testing.T) {
	tests := []struct {
		name       string
		a, b       string
		wantAmount float64
		wantUnit   string
		wantA      float64
		wantAUnit  string
		wantB      float64
		wantBUnit  string
	}{
		{
			name: "g and kg", a: "500g flour", b: "1kg flour",
			wantAmount: 1500, wantUnit: "g", wantA: 500, wantAUnit: "g", wantB: 1000, wantBUnit: "g",
		},
		{
			name: "ml and L", a: "250ml flour", b: "2L flour",
			wantAmount: 2250, wantUnit: "ml", wantA: 250, wantAUnit: "ml", wantB: 2000, wantBUnit: "ml",
		},
		{
			name: "ml and l", a: "250ml flour", b: "0.5l flour",
			wantAmount: 750, wantUnit: "ml", wantA: 250, wantAUnit: "ml", wantB: 500, wantBUnit: "ml",
		},
		{
			name: "L and l", a: "0.25L flour", b: "0.5l flour",
			wantAmount: 750, wantUnit: "ml", wantA: 250, wantAUnit: "ml", wantB: 500, wantBUnit: "ml",
		},
		{
			name: "kg on its own", a: "1kg flour", b: "2kg flour",
			wantAmount: 3000, wantUnit: "g", wantA: 1000, wantAUnit: "g", wantB: 2000, wantBUnit: "g",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, warnings := groceriesOf(testRecipe(t, "bread", 1, tt.a), testRecipe(t, "cake", 1, tt.b))

			assertItem(t, onlyItem(t, items), tt.wantAmount, tt.wantUnit,
				share("bread", "Bread", tt.wantA, tt.wantAUnit),
				share("cake", "Cake", tt.wantB, tt.wantBUnit),
			)
			assertWarnings(t, warnings, nil)
		})
	}
}

// The only conversions are kg to g and L to ml. A grocery check is keyed by name
// and unit, so a unit that changed with the amount would lose the check.
func TestAssembleKeepsAGroceryItemsUnitWhenItsAmountGrows(t *testing.T) {
	for _, ingredient := range []string{"900g flour", "1100g flour"} {
		items, _ := groceriesOf(testRecipe(t, "bread", 1, ingredient))

		if got := onlyItem(t, items).Unit; got != "g" {
			t.Errorf("%s: unit = %q, want g", ingredient, got)
		}
	}
}

func TestAssembleWarnsOnceAboutAUnitCaseClash(t *testing.T) {
	items, warnings := groceriesOf(
		testRecipe(t, "bread", 1, "100g flour"),
		testRecipe(t, "cake", 1, "100G flour"),
		testRecipe(t, "scones", 1, "100G flour"),
		testRecipe(t, "waffles", 1, "100g flour"),
	)

	if len(items) != 2 {
		t.Fatalf("got %d grocery items, want 2 separate ones: %+v", len(items), items)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %+v, want 1", warnings)
	}
	for _, want := range []string{`"flour"`, `"G"`, `"g"`, "capitalisation"} {
		if !strings.Contains(warnings[0].Message, want) {
			t.Errorf("warning %q does not mention %q", warnings[0].Message, want)
		}
	}
}

// kg and L convert, so a misspelt capital must be compared as it was written.
func TestAssembleWarnsAboutAUnitCaseClashOnConvertibleUnits(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want []string
	}{
		{name: "Kg beside kg", a: "1kg flour", b: "1Kg flour", want: []string{`"Kg"`, `"kg"`}},
		{name: "KG beside g", a: "100g flour", b: "1KG flour"},
		{name: "ML beside ml", a: "100ml milk", b: "100ML milk", want: []string{`"ML"`, `"ml"`}},
		{name: "L beside l merge, so nothing is left to catch", a: "1L milk", b: "1l milk"},
		{name: "kg converts to the g that G nearly spells", a: "1kg flour", b: "100G flour", want: []string{`"G"`, `"g"`}},
		{name: "L converts to the ml that ML nearly spells", a: "1L milk", b: "100ML milk", want: []string{`"ML"`, `"ml"`}},
		{name: "l converts to the ml that Ml nearly spells", a: "1l milk", b: "100Ml milk", want: []string{`"Ml"`, `"ml"`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, warnings := groceriesOf(testRecipe(t, "first", 1, tt.a), testRecipe(t, "second", 1, tt.b))
			if tt.want == nil {
				if len(warnings) != 0 {
					t.Fatalf("warnings = %+v, want none", warnings)
				}
				return
			}
			if len(warnings) != 1 || warnings[0].Code != domain.CodeUnitCaseClash {
				t.Fatalf("warnings = %+v, want one unit_case_clash", warnings)
			}
			for _, want := range tt.want {
				if !strings.Contains(warnings[0].Message, want) {
					t.Errorf("warning %q does not mention %q", warnings[0].Message, want)
				}
			}
		})
	}
}

// kg and g land on one grocery item, so G beside both is one clash, not two.
func TestAssembleWarnsOnceWhenAClashReachesAUnitThroughTwoSpellings(t *testing.T) {
	_, warnings := groceriesOf(
		testRecipe(t, "bread", 1, "1kg flour"),
		testRecipe(t, "cake", 1, "100G flour"),
		testRecipe(t, "scones", 1, "100g flour"),
	)

	if len(warnings) != 1 {
		t.Errorf("warnings = %+v, want 1", warnings)
	}
}

func TestAssembleScalesGroceriesToTheMealsServings(t *testing.T) {
	tests := []struct {
		name         string
		servingCount float64
		mealServings float64
		ingredient   string
		wantAmount   float64
		wantUnit     string
	}{
		{name: "more servings", servingCount: 4, mealServings: 8, ingredient: "400g pasta", wantAmount: 800, wantUnit: "g"},
		{name: "fewer servings", servingCount: 4, mealServings: 2, ingredient: "400g pasta", wantAmount: 200, wantUnit: "g"},
		{name: "the recipe's own servings", servingCount: 4, mealServings: 4, ingredient: "4 eggs", wantAmount: 4},
		{name: "a fractional recipe", servingCount: 2.5, mealServings: 5, ingredient: "100g pasta", wantAmount: 200, wantUnit: "g"},
		{name: "an amount without a unit", servingCount: 2, mealServings: 5, ingredient: "1 salt", wantAmount: 2.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := testPlan(day("monday", meal("dinner", "scaled", withServings(tt.mealServings))))

			view := assemble(plan, testRecipe(t, "scaled", tt.servingCount, tt.ingredient))

			item := onlyItem(t, view.Groceries.Items)
			if item.Amount != tt.wantAmount || item.Unit != tt.wantUnit {
				t.Errorf("total = %v %q, want %v %q", item.Amount, item.Unit, tt.wantAmount, tt.wantUnit)
			}
		})
	}
}

// Validation will reject a recipe without servings. Until then there is no
// ratio to apply, so the ingredient comes through as written.
func TestAssembleLeavesIngredientsOfARecipeWithoutServingsUnscaled(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "unsized", withServings(4))))

	view := assemble(plan, testRecipe(t, "unsized", 0, "300g flour"))

	if got := onlyItem(t, view.Groceries.Items).Amount; got != 300 {
		t.Errorf("amount = %v, want 300", got)
	}
}
