package domain_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

// oats is a food per 100 g with two portions.
var oats = domain.Food{
	ID: 7, Name: "Płatki owsiane", Basis: "g",
	Macros:   domain.Macros{Calories: 380, Protein: 13, Carbs: 60, Fat: 7},
	Portions: []domain.Portion{{Name: "łyżka", Amount: 10}, {Name: "Szklanka", Amount: 90}},
}

func near(got, want domain.Macros) bool {
	close := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	return close(got.Calories, want.Calories) && close(got.Protein, want.Protein) && close(got.Carbs, want.Carbs) && close(got.Fat, want.Fat)
}

func TestAFoodEntryCopiesTheFood(t *testing.T) {
	entry := domain.NewFoodEntry(oats, 2, "łyżka")

	want := domain.FoodEntry{
		FoodID: 7, Name: "Płatki owsiane", Basis: "g",
		Per100:   domain.Macros{Calories: 380, Protein: 13, Carbs: 60, Fat: 7},
		Portions: []domain.Portion{{Name: "łyżka", Amount: 10}, {Name: "Szklanka", Amount: 90}},
		Amount:   2, Unit: "łyżka",
	}
	if !reflect.DeepEqual(entry, want) {
		t.Errorf("entry = %+v, want %+v", entry, want)
	}
	oats.Portions[0].Amount = 15
	defer func() { oats.Portions[0].Amount = 10 }()
	if entry.Portions[0].Amount != 10 {
		t.Errorf("the entry shares its portions with the food")
	}
}

func TestAFoodEntryCountsAnAmountInTheBasisUnit(t *testing.T) {
	got := domain.NewFoodEntry(oats, 50, "g").Macros()

	if want := (domain.Macros{Calories: 190, Protein: 6.5, Carbs: 30, Fat: 3.5}); !near(got, want) {
		t.Errorf("50 g of oats = %+v, want %+v", got, want)
	}
}

func TestAFoodEntryCountsPortionsByTheirCopiedAmount(t *testing.T) {
	entry := domain.NewFoodEntry(oats, 2, "łyżka")
	if got, want := entry.Quantity(), 20.0; got != want {
		t.Errorf("2 łyżka = %v g, want %v", got, want)
	}
	// Portion names compare ignoring case.
	if got, want := domain.NewFoodEntry(oats, 0.5, "szklanka").Macros(), (domain.Macros{Calories: 171, Protein: 5.85, Carbs: 27, Fat: 3.15}); !near(got, want) {
		t.Errorf("half a szklanka = %+v, want %+v", got, want)
	}
}

func TestAFoodEntryRescalesFromItsCopyNotTheFood(t *testing.T) {
	entry := domain.NewFoodEntry(oats, 50, "g")
	changed := oats
	changed.Macros = domain.Macros{Calories: 1000, Protein: 1, Carbs: 1, Fat: 1}
	changed.Portions = []domain.Portion{{Name: "łyżka", Amount: 50}}

	rescaled := entry.WithAmount(3, "łyżka")

	if got, want := rescaled.Macros(), (domain.Macros{Calories: 114, Protein: 3.9, Carbs: 18, Fat: 2.1}); !near(got, want) {
		t.Errorf("3 łyżka = %+v, want %+v from the copied 10 g portion and macros", got, want)
	}
	if rescaled.Name != "Płatki owsiane" || rescaled.FoodID != 7 || len(rescaled.Portions) != 2 {
		t.Errorf("rescaling changed the copy: %+v", rescaled)
	}
	if got, want := rescaled.WithAmount(100, "g").Macros(), oats.Macros; !near(got, want) {
		t.Errorf("back to 100 g = %+v, want %+v", got, want)
	}
}

func foodProblems(entry domain.FoodEntry) map[string]string {
	found := map[string]string{}
	for _, problem := range entry.Validate().Errors() {
		found[problem.Location] = problem.Message
	}
	return found
}

func TestAFoodEntryTakesOnlyThePositiveAmountsInItsBasisOrPortions(t *testing.T) {
	for _, unit := range []string{"g", "łyżka", "ŁYŻKA", "Szklanka"} {
		if got := foodProblems(domain.NewFoodEntry(oats, 1.5, unit)); len(got) != 0 {
			t.Errorf("1.5 %s problems = %v, want none", unit, got)
		}
	}
	for _, unit := range []string{"ml", "kg", "", "szt"} {
		want := map[string]string{"unit": "Choose g or one of the food's portions."}
		if got := foodProblems(domain.NewFoodEntry(oats, 1, unit)); !reflect.DeepEqual(got, want) {
			t.Errorf("1 %q problems = %v, want %v", unit, got, want)
		}
	}
	for _, amount := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		want := map[string]string{"amount": "Enter an amount above 0."}
		if got := foodProblems(domain.NewFoodEntry(oats, amount, "g")); !reflect.DeepEqual(got, want) {
			t.Errorf("%v g problems = %v, want %v", amount, got, want)
		}
	}
}

func TestADayCountsFoodEntries(t *testing.T) {
	porridge := domain.Entry{ID: 1, Date: "2026-12-05", MealTypeID: breakfast.ID, Food: ptr(domain.NewFoodEntry(oats, 50, "g"))}
	coffee := calorieEntry(2, breakfast, "Coffee", 30, nil, nil, nil)

	day := domain.AssembleDay("2026-12-05", []domain.MealType{breakfast}, []domain.Entry{porridge, coffee})

	if want := (domain.Macros{Calories: 220, Protein: 6.5, Carbs: 30, Fat: 3.5}); !near(day.Totals, want) {
		t.Errorf("totals = %+v, want %+v", day.Totals, want)
	}
	if porridge.Name() != "Płatki owsiane" || coffee.Name() != "Coffee" {
		t.Errorf("names = %q, %q", porridge.Name(), coffee.Name())
	}
}

func ptr[T any](value T) *T { return &value }
