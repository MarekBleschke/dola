package domain_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

func foodEntry(id domain.EntryID, foodID domain.FoodID, name string) domain.Entry {
	return domain.Entry{ID: id, MealTypeID: breakfast.ID, Food: &domain.FoodEntry{FoodID: foodID, Name: name, Basis: "g", Amount: 50, Unit: "g"}}
}

func recipeEntry(id domain.EntryID, recipeID domain.RecipeID, name string) domain.Entry {
	return domain.Entry{ID: id, MealTypeID: breakfast.ID, Recipe: &domain.RecipeEntry{RecipeID: recipeID, Name: name, Servings: 1}}
}

func ids(entries []domain.Entry) []domain.EntryID {
	found := []domain.EntryID{}
	for _, entry := range entries {
		found = append(found, entry.ID)
	}
	return found
}

func TestAnEntrysSourceIsItsFoodOrRecipeElseItsNameIgnoringCase(t *testing.T) {
	for _, tt := range []struct {
		entry domain.Entry
		want  string
	}{
		{foodEntry(1, 7, "Oats"), "food:7"},
		{foodEntry(1, 0, " Old Oats "), "food-name:old oats"},
		{recipeEntry(1, 12, "Chili"), "recipe:12"},
		{recipeEntry(1, 0, "CHILI"), "recipe-name:chili"},
		{calorieEntry(1, breakfast, "  Coffee ", 30, nil, nil, nil), "calorie:coffee"},
	} {
		if got := tt.entry.Source(); got != tt.want {
			t.Errorf("source of %q = %q, want %q", tt.entry.Name(), got, tt.want)
		}
	}
}

func TestEntriesOfTheSameNameButDifferentKindsAreDifferentSources(t *testing.T) {
	sources := map[string]bool{}
	for _, entry := range []domain.Entry{foodEntry(1, 0, "Chili"), recipeEntry(2, 0, "Chili"), calorieEntry(3, breakfast, "Chili", 400, nil, nil, nil)} {
		sources[entry.Source()] = true
	}
	if len(sources) != 3 {
		t.Errorf("sources = %v, want three", sources)
	}
}

func TestRecentKeepsTheNewestEntryOfEachSourceNewestFirst(t *testing.T) {
	newestFirst := []domain.Entry{
		calorieEntry(9, breakfast, "coffee", 35, nil, nil, nil),
		recipeEntry(8, 12, "Chili"),
		foodEntry(7, 3, "Oats"),
		recipeEntry(6, 12, "Chili"),
		foodEntry(5, 3, "Oats (old name)"),
		calorieEntry(4, breakfast, "Coffee", 30, nil, nil, nil),
		foodEntry(3, 4, "Oats"),
	}

	got := domain.Recent(newestFirst)

	if want := []domain.EntryID{9, 8, 7, 3}; !reflect.DeepEqual(ids(got), want) {
		t.Errorf("recent = %v, want %v", ids(got), want)
	}
}

func TestRecentHoldsAtMostTheLimit(t *testing.T) {
	newestFirst := []domain.Entry{}
	for i := 30; i >= 1; i-- {
		newestFirst = append(newestFirst, calorieEntry(domain.EntryID(i), breakfast, fmt.Sprintf("Meal %d", i), 100, nil, nil, nil))
	}

	got := domain.Recent(newestFirst)

	if len(got) != domain.RecentLimit || domain.RecentLimit != 20 {
		t.Fatalf("recent holds %d of limit %d, want 20", len(got), domain.RecentLimit)
	}
	if got[0].ID != 30 || got[19].ID != 11 {
		t.Errorf("recent = %v, want the newest twenty, 30 down to 11", ids(got))
	}
}

func TestNothingRecentWithoutEntries(t *testing.T) {
	if got := domain.Recent(nil); got == nil || len(got) != 0 {
		t.Errorf("recent = %#v, want an empty list", got)
	}
}
