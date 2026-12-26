package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// Fractional servings scale the macros as well as the groceries.
func TestAssembleScalesMacrosByFractionalServings(t *testing.T) {
	plan := testPlan(day("monday", meal("dinner", "chili", withServings(1.5))))

	view := assemble(plan,
		withMacros(testRecipe(t, "chili", 2, "200g beef"), domain.Macros{Protein: 10, Carbs: 20, Fat: 4, Calories: 200}),
	)

	want := domain.Macros{Protein: 15, Carbs: 30, Fat: 6, Calories: 300}
	if got := view.Summary.Days[0].Meals[0].Macros; got != want {
		t.Errorf("meal Macros = %+v, want %+v", got, want)
	}
	if got := view.Summary.Days[0].Macros; got != want {
		t.Errorf("day Macros = %+v, want %+v", got, want)
	}
	// 200g * 1.5/2 = 150g
	if got := groceryItem(t, view, "beef").Amount; got != 150 {
		t.Errorf("beef amount = %v, want 150", got)
	}
}
