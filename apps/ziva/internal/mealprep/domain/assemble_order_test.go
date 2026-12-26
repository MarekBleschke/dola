package domain_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// reversed orders names Z-A. No built-in order gives this result, so it shows
// that Assemble sorts with the compare it is handed.
func reversed(a, b string) int {
	return strings.Compare(b, a)
}

func TestAssembleSortsGroceriesWithTheGivenCompare(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "soup")))
	recipe := testRecipe(t, "soup", 1, "100g apple", "100g carrot")

	view := domain.Assemble(plan, []domain.Recipe{recipe}, reversed)

	var names []string
	for _, item := range view.Groceries.Items {
		names = append(names, item.Name)
	}
	if want := []string{"carrot", "apple"}; !slices.Equal(names, want) {
		t.Errorf("items = %v, want %v", names, want)
	}
}

func TestAssembleSortsSharesWithTheGivenCompare(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "apple-bake"), meal("dinner", "zucchini-bake")))
	recipes := []domain.Recipe{
		testRecipe(t, "apple-bake", 1, "100g rice"),
		testRecipe(t, "zucchini-bake", 1, "100g rice"),
	}

	view := domain.Assemble(plan, recipes, reversed)

	shares := onlyItem(t, view.Groceries.Items).Recipes
	if got, want := shares[0].RecipeName, "Zucchini Bake"; got != want {
		t.Errorf("first share = %q, want %q", got, want)
	}
}

func TestAssembleSortsUnplacedRecipesWithTheGivenCompare(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "apple-bake"), meal("dinner", "zucchini-bake")))
	recipes := []domain.Recipe{
		testRecipe(t, "apple-bake", 1, "100g rice"),
		testRecipe(t, "zucchini-bake", 1, "100g rice"),
	}

	view := domain.Assemble(plan, recipes, reversed)

	if got, want := view.Guide.Recipes[0].Name, "Zucchini Bake"; got != want {
		t.Errorf("first guide recipe = %q, want %q", got, want)
	}
}

// Names a locale treats as equal still need one order, or the list could
// change between loads.
func TestAssembleKeepsAStableOrderForNamesTheCompareCallsEqual(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "soup")))
	recipe := testRecipe(t, "soup", 1, "100g beta", "100g alpha", "100ml alpha")
	equal := func(string, string) int { return 0 }

	view := domain.Assemble(plan, []domain.Recipe{recipe}, equal)

	var got []string
	for _, item := range view.Groceries.Items {
		got = append(got, item.Name+" "+item.Unit)
	}
	if want := []string{"alpha g", "alpha ml", "beta g"}; !slices.Equal(got, want) {
		t.Errorf("items = %v, want %v", got, want)
	}
}
