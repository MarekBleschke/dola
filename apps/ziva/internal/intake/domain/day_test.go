package domain_test

import (
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

var (
	breakfast = domain.MealType{ID: 1, Name: "Breakfast"}
	lunch     = domain.MealType{ID: 2, Name: "Lunch"}
	snack     = domain.MealType{ID: 4, Name: "Snack"}
)

func grams(value float64) *float64 { return &value }

func kcal(value float64) *float64 { return &value }

func calorieEntry(id domain.EntryID, mealType domain.MealType, name string, calories float64, protein, carbs, fat *float64) domain.Entry {
	return domain.Entry{
		ID: id, Date: "2026-12-05", MealTypeID: mealType.ID,
		Calorie: domain.CalorieEntry{Name: name, Calories: kcal(calories), Protein: protein, Carbs: carbs, Fat: fat},
	}
}

func TestADayGroupsEntriesByMealTypeInTheMealTypesOrder(t *testing.T) {
	toast := calorieEntry(1, snack, "Toast", 200, nil, nil, nil)
	porridge := calorieEntry(2, breakfast, "Porridge", 350, nil, nil, nil)
	coffee := calorieEntry(3, breakfast, "Coffee", 30, nil, nil, nil)

	day := domain.AssembleDay("2026-12-05", []domain.MealType{breakfast, lunch, snack}, []domain.Entry{toast, porridge, coffee})

	var got []string
	for _, group := range day.Groups {
		names := group.MealType.Name + ":"
		for _, entry := range group.Entries {
			names += " " + entry.Calorie.Name
		}
		got = append(got, names)
	}
	want := []string{"Breakfast: Porridge Coffee", "Lunch:", "Snack: Toast"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %q, want %q", got, want)
	}
	if day.Date != "2026-12-05" {
		t.Errorf("date = %q", day.Date)
	}
}

func TestADayTotalsEachMealTypeAndTheWholeDayCountingMissingMacrosAsZero(t *testing.T) {
	entries := []domain.Entry{
		calorieEntry(1, breakfast, "Porridge", 350, grams(12), grams(55.5), grams(7)),
		calorieEntry(2, breakfast, "Coffee with milk", 30, grams(1.5), nil, nil),
		calorieEntry(3, lunch, "Restaurant pasta", 800, nil, nil, nil),
		calorieEntry(4, snack, "Protein bar", 210, grams(20), grams(18), nil),
	}

	day := domain.AssembleDay("2026-12-05", []domain.MealType{breakfast, lunch, snack}, entries)

	wantGroups := []domain.Macros{
		{Calories: 380, Protein: 13.5, Carbs: 55.5, Fat: 7},
		{Calories: 800},
		{Calories: 210, Protein: 20, Carbs: 18},
	}
	for i, group := range day.Groups {
		if group.Totals != wantGroups[i] {
			t.Errorf("%s totals = %+v, want %+v", group.MealType.Name, group.Totals, wantGroups[i])
		}
	}
	want := domain.Macros{Calories: 1390, Protein: 33.5, Carbs: 73.5, Fat: 7}
	if day.Totals != want {
		t.Errorf("day totals = %+v, want %+v", day.Totals, want)
	}
}

func TestAnEmptyDayHasEveryMealTypeAndZeroTotals(t *testing.T) {
	day := domain.AssembleDay("2026-12-05", []domain.MealType{breakfast, lunch}, nil)

	if len(day.Groups) != 2 || day.Groups[0].Entries == nil || len(day.Groups[1].Entries) != 0 {
		t.Errorf("groups = %+v, want two empty groups", day.Groups)
	}
	if day.Totals != (domain.Macros{}) {
		t.Errorf("totals = %+v, want zero", day.Totals)
	}
}
