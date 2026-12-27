package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

func open(t *testing.T) *sql.DB {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func add(t *testing.T, entries *store.Entries, entry domain.Entry) domain.Entry {
	t.Helper()
	added, err := entries.AddEntries(context.Background(), []domain.Entry{entry})
	if err != nil {
		t.Fatal(err)
	}
	return added[0]
}

func coffee(date domain.Date, mealType domain.MealTypeID, name string) domain.Entry {
	return domain.Entry{Date: date, MealTypeID: mealType, Calorie: domain.CalorieEntry{Name: name, Calories: kcal(30)}}
}

func kcal(value float64) *float64 { return &value }

func names(entries []domain.Entry) []string {
	found := []string{}
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	return found
}

func TestLatestEntriesAreAMealTypesEntriesOnAnyDateNewestFirst(t *testing.T) {
	entries := store.NewEntries(open(t))
	add(t, entries, coffee("2026-12-05", 1, "Later date, added first"))
	add(t, entries, coffee("2026-12-01", 1, "Earlier date, added second"))
	add(t, entries, coffee("2026-12-05", 2, "Lunch"))
	add(t, entries, coffee("2026-12-03", 1, "Added last"))

	got, err := entries.LatestEntries(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"Added last", "Earlier date, added second", "Later date, added first"}
	if !reflect.DeepEqual(names(got), want) {
		t.Errorf("latest = %v, want %v", names(got), want)
	}
}

func TestLatestEntriesReadOnlyTheNewestTwoHundred(t *testing.T) {
	entries := store.NewEntries(open(t))
	for i := 1; i <= 205; i++ {
		add(t, entries, coffee("2026-12-05", 1, fmt.Sprintf("Entry %d", i)))
	}

	got, err := entries.LatestEntries(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 200 || got[0].Name() != "Entry 205" || got[199].Name() != "Entry 6" {
		t.Errorf("latest holds %d, from %q to %q; want 200, Entry 205 to Entry 6", len(got), got[0].Name(), got[len(got)-1].Name())
	}
}

func TestLatestEntriesOfAnUnusedMealTypeAreEmpty(t *testing.T) {
	got, err := store.NewEntries(open(t)).LatestEntries(context.Background(), 3)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("latest = %#v, %v; want an empty list", got, err)
	}
}

func TestAnEntryIsFoundByIDOnWhateverDateWithItsCopy(t *testing.T) {
	entries := store.NewEntries(open(t))
	oats := add(t, entries, domain.Entry{Date: "2026-11-30", MealTypeID: 1, PlanName: "Prep week", Food: &domain.FoodEntry{
		FoodID: 7, Name: "Oats", Basis: "g", Per100: domain.Macros{Calories: 380, Protein: 13, Carbs: 60, Fat: 7},
		Portions: []domain.Portion{{Name: "łyżka", Amount: 10}, {Name: "szklanka", Amount: 90}}, Amount: 1.5, Unit: "szklanka",
	}})
	add(t, entries, coffee("2026-12-05", 1, "Coffee"))

	got, err := entries.EntryByID(context.Background(), oats.ID)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, oats) {
		t.Errorf("entry = %+v, want %+v", got, oats)
	}
}

func TestCalorieEntriesWithAndWithoutKcalAreStoredAsTheyAre(t *testing.T) {
	entries := store.NewEntries(open(t))
	ctx := context.Background()
	placeholder := domain.Entry{Date: "2026-12-05", MealTypeID: 1, PlanName: "Prep week", Calorie: domain.CalorieEntry{Name: "Eat out"}}
	if _, err := entries.AddEntries(ctx, []domain.Entry{placeholder, coffee("2026-12-05", 1, "Coffee")}); err != nil {
		t.Fatal(err)
	}

	got, err := entries.EntriesOn(ctx, "2026-12-05")
	if err != nil {
		t.Fatal(err)
	}

	placeholder.ID = 1
	want := []domain.Entry{placeholder, coffee("2026-12-05", 1, "Coffee")}
	want[1].ID = 2
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}
}

func TestAMissingEntryIsNotFoundByID(t *testing.T) {
	_, err := store.NewEntries(open(t)).EntryByID(context.Background(), 99)
	if !errors.Is(err, app.ErrEntryNotFound) {
		t.Errorf("err = %v, want ErrEntryNotFound", err)
	}
}
