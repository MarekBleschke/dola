package domain_test

import (
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// Saving a plan sorts its meals by meal type. Assemble keeps the order the plan
// holds, because warnings locate meals by their index in the plan.
func TestAssembleKeepsMealsInPlanOrder(t *testing.T) {
	plan := testPlan(day("monday",
		meal("dinner", "recipe"),
		meal("breakfast", "recipe"),
		meal("snack", "recipe"),
	))

	view := assemble(plan, testRecipe(t, "recipe", 1, "100g rice"))

	var got []string
	for _, m := range view.Summary.Days[0].Meals {
		got = append(got, m.MealType)
	}
	want := []string{"dinner", "breakfast", "snack"}
	if !slices.Equal(got, want) {
		t.Errorf("meal types = %v, want %v (plan order)", got, want)
	}
}

// Two days with the same label back to back stay two days.
func TestAssembleKeepsAdjacentRepeatedDaysSeparate(t *testing.T) {
	plan := testPlan(
		day("saturday", meal("breakfast", "recipe")),
		day("saturday", meal("dinner", "recipe")),
	)

	view := assemble(plan, withMacros(testRecipe(t, "recipe", 1, "100g rice"), domain.Macros{Calories: 100}))

	if len(view.Summary.Days) != 2 {
		t.Fatalf("len(Days) = %d, want 2 (one per day)", len(view.Summary.Days))
	}
	for i, wantType := range []string{"breakfast", "dinner"} {
		d := view.Summary.Days[i]
		if len(d.Meals) != 1 || d.Meals[0].MealType != wantType || d.Macros.Calories != 100 {
			t.Errorf("Days[%d] = %+v, want one %s totalling 100 calories", i, d, wantType)
		}
	}
}

func TestAssembleTotalsEveryMacroOfADay(t *testing.T) {
	plan := testPlan(day("monday", meal("lunch", "rice"), meal("dinner", "beans")))

	view := assemble(plan,
		withMacros(testRecipe(t, "rice", 1, "100g rice"), domain.Macros{Protein: 10, Carbs: 20.5, Fat: 4, Calories: 200}),
		withMacros(testRecipe(t, "beans", 1, "100g beans"), domain.Macros{Protein: 1, Carbs: 2.25, Fat: 3, Calories: 4}),
	)

	want := domain.Macros{Protein: 11, Carbs: 22.75, Fat: 7, Calories: 204}
	if got := view.Summary.Days[0].Macros; got != want {
		t.Errorf("day macros = %+v, want %+v", got, want)
	}
}

// 404.7*(1/6) is 67.44999..., which would round the other way from 67.45: the
// average must be a plain division.
func TestAssembleAveragePerDayIsAPlainDivision(t *testing.T) {
	days := []domain.Day{day("monday", meal("dinner", "feast"))}
	for range 5 {
		days = append(days, day("fast"))
	}

	view := assemble(testPlan(days...), withMacros(testRecipe(t, "feast", 1, "1 feast"), domain.Macros{Protein: 404.7}))

	if got, want := view.Summary.AveragePerDay.Protein, 67.45; got != want {
		t.Errorf("average protein = %v, want %v", got, want)
	}
}
