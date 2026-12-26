package store_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

var (
	_ app.MealTypeReader = (*store.MealTypes)(nil)
	_ app.EntryStore     = (*store.Entries)(nil)
	_ app.GoalStore      = (*store.Goals)(nil)
	_ app.FoodReader     = (*store.Foods)(nil)
)

func TestMealTypesAreReadInMealPrepsOrder(t *testing.T) {
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`UPDATE mealprep_meal_types SET position = 10 WHERE name = 'Breakfast'`); err != nil {
		t.Fatal(err)
	}

	got, err := store.NewMealTypes(db).ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.MealType{{ID: 2, Name: "Lunch"}, {ID: 3, Name: "Dinner"}, {ID: 4, Name: "Snack"}, {ID: 1, Name: "Breakfast"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("meal types = %+v, want %+v", got, want)
	}
}
