package command_test

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mealprepcatalog "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
)

// newWiredWithCatalog builds the server over meal prep's fixture Catalog.
func newWiredWithCatalog(t *testing.T) *wired {
	t.Helper()
	schema, err := os.ReadFile("../mealprep/catalog/testdata/catalog.sql")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	catalog := mealprepcatalog.Open(path)
	t.Cleanup(func() { _ = catalog.Close() })
	return newWiredWith(t, catalog)
}

type intakeFood struct {
	ID       int64              `json:"id"`
	Name     string             `json:"name"`
	Basis    string             `json:"basis"`
	Macros   map[string]float64 `json:"macros"`
	Portions []map[string]any   `json:"portions"`
}

// foods lists the user's Food library.
func (w *wired) foods() []intakeFood {
	w.t.Helper()
	var listed []intakeFood
	w.json(http.MethodGet, "/foods", nil, &listed)
	return listed
}

type intakeDay struct {
	MealTypes []struct {
		Entries []struct {
			Name string `json:"name"`
			Food struct {
				FoodID int64  `json:"foodId"`
				Unit   string `json:"unit"`
			} `json:"food"`
			Calories *float64 `json:"calories"`
		} `json:"entries"`
	} `json:"mealTypes"`
	Totals map[string]float64 `json:"totals"`
}

// A Catalog product picked in intake becomes a Food only when its entry is
// saved, and the next entry of that product reuses the Food.
func TestAFoodEntryOfACatalogProductCopiesItIntoAFoodOnce(t *testing.T) {
	w := newWiredWithCatalog(t)

	var day intakeDay
	w.json(http.MethodPost, "/intake-days/2026-12-05/food-entries", map[string]any{
		"mealTypeId": 1, "catalogKey": "off:5901234123457", "amount": 2, "unit": "porcja",
	}, &day)
	foods := w.foods()
	if len(foods) != 1 || foods[0].Name != "Ser żółty Gouda (Mlekovita)" {
		t.Fatalf("foods = %+v, want the Gouda copied in", foods)
	}
	entry := day.MealTypes[0].Entries[0]
	if entry.Name != "Ser żółty Gouda (Mlekovita)" || entry.Food.FoodID != foods[0].ID || entry.Food.Unit != "porcja" {
		t.Errorf("entry = %+v, want a copy of food %d in porcja", entry, foods[0].ID)
	}
	if day.Totals["calories"] != 140 {
		t.Errorf("2 porcja of 20 g at 350 kcal = %v kcal, want 140", day.Totals["calories"])
	}

	w.json(http.MethodPost, "/intake-days/2026-12-06/food-entries", map[string]any{
		"mealTypeId": 2, "catalogKey": "off:5901234123457", "amount": 30, "unit": "g",
	}, &day)
	if again := w.foods(); len(again) != 1 {
		t.Errorf("foods after a second entry = %+v, want the Gouda reused", again)
	}
	if got := day.MealTypes[1].Entries[0].Food.FoodID; got != foods[0].ID {
		t.Errorf("second entry copies food %d, want %d", got, foods[0].ID)
	}
}

// An entry that can't be saved leaves no Food behind, whether it names a
// Catalog product or a new Food.
func TestARefusedFoodEntryCreatesNoFood(t *testing.T) {
	w := newWiredWithCatalog(t)

	for _, body := range []map[string]any{
		{"mealTypeId": 1, "catalogKey": "off:5901234123457", "amount": 0, "unit": "g"},
		{"mealTypeId": 1, "catalogKey": "off:5901234123457", "amount": 1, "unit": "szklanka"},
		{"mealTypeId": 99, "catalogKey": "off:5901234123457", "amount": 1, "unit": "g"},
		{"mealTypeId": 1, "amount": 0, "unit": "g", "newFood": map[string]any{
			"name": "Ciasto babci", "basis": "g", "macros": map[string]any{"calories": 400, "protein": 5, "carbs": 50, "fat": 20},
		}},
	} {
		if got := w.send(http.MethodPost, "/intake-days/2026-12-05/food-entries", body); got.Code != http.StatusUnprocessableEntity {
			t.Errorf("%v = %d %s, want 422", body, got.Code, got.Body)
		}
	}
	if foods := w.foods(); len(foods) != 0 {
		t.Errorf("foods = %+v, want none", foods)
	}
}

// A custom food with macros becomes a new Food, with the grams in one of its
// unit as a portion, and the entry copies it.
func TestAFoodEntryOfANewFoodCreatesTheFood(t *testing.T) {
	w := newWired(t)

	newFood := map[string]any{
		"name": "Jajko", "basis": "g",
		"macros":  map[string]any{"calories": 140, "protein": 12, "carbs": 1, "fat": 10},
		"portion": map[string]any{"name": "szt", "amount": 50},
	}
	var day intakeDay
	w.json(http.MethodPost, "/intake-days/2026-12-05/food-entries", map[string]any{"mealTypeId": 1, "newFood": newFood, "amount": 2, "unit": "szt"}, &day)
	foods := w.foods()
	if len(foods) != 1 || foods[0].Name != "Jajko" || len(foods[0].Portions) != 1 {
		t.Fatalf("foods = %+v, want Jajko with its szt", foods)
	}
	if entry := day.MealTypes[0].Entries[0]; entry.Food.FoodID != foods[0].ID || day.Totals["calories"] != 140 {
		t.Errorf("entry = %+v, totals %v, want 2 szt of Jajko at 140 kcal", entry, day.Totals)
	}

	// A new Food is always new, even with a name a Food has.
	w.json(http.MethodPost, "/intake-days/2026-12-05/food-entries", map[string]any{"mealTypeId": 1, "newFood": newFood, "amount": 100, "unit": "g"}, nil)
	if foods := w.foods(); len(foods) != 2 {
		t.Errorf("foods = %+v, want two called Jajko", foods)
	}
}

// What is wrong with a Catalog product or a new Food is located in the field
// that names it.
func TestAFoodEntryLocatesWhatIsWrongWithItsFood(t *testing.T) {
	w := newWiredWithCatalog(t)

	for _, tt := range []struct {
		body     map[string]any
		location string
	}{
		{map[string]any{"catalogKey": "off:0000"}, "catalogKey"},
		{map[string]any{"catalogKey": "off:5900000000028"}, "catalogKey"},
		{map[string]any{"newFood": map[string]any{"name": " ", "basis": "g", "macros": map[string]any{"calories": 1, "protein": 0, "carbs": 0, "fat": 0}}}, "newFood.name"},
		{map[string]any{"foodId": 1, "catalogKey": "off:5901234123457"}, "foodId"},
		{map[string]any{}, "foodId"},
	} {
		body := map[string]any{"mealTypeId": 1, "amount": 1, "unit": "g"}
		for key, value := range tt.body {
			body[key] = value
		}
		got := w.send(http.MethodPost, "/intake-days/2026-12-05/food-entries", body)
		if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), `"location":"`+tt.location+`"`) {
			t.Errorf("%v = %d %s, want a problem at %s", tt.body, got.Code, got.Body, tt.location)
		}
	}
}
