package api_test

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// fakeFoodResolver stands in for meal prep's foods: the Catalog has Gouda,
// with a porcja of 20 g, and an incomplete product, and a new Food needs a
// name.
type fakeFoodResolver struct{}

func (fakeFoodResolver) WithFood(ctx context.Context, ref app.FoodReference, use func(context.Context, domain.Food) error) error {
	switch {
	case ref.CatalogKey == "off:gouda":
		return use(ctx, domain.Food{ID: 7, Name: "Gouda", Basis: "g", Macros: domain.Macros{Calories: 350}, Portions: []domain.Portion{{Name: "porcja", Amount: 20}}})
	case ref.CatalogKey == "off:incomplete":
		return app.ErrCatalogProductIncomplete
	case ref.CatalogKey != "":
		return app.ErrCatalogProductNotFound
	case strings.TrimSpace(ref.New.Name) == "":
		return &app.InvalidFoodError{Problems: []diagnostics.Diagnostic[string]{{Severity: diagnostics.Error, Location: "name", Message: "Enter a name."}}}
	}
	n := ref.New
	food := domain.Food{ID: 8, Name: n.Name, Basis: n.Basis, Macros: n.Macros}
	if n.Portion != nil {
		food.Portions = []domain.Portion{*n.Portion}
	}
	return use(ctx, food)
}

func TestAFoodEntryCopiesACatalogProductOrANewFood(t *testing.T) {
	days := serveDays(t)

	days.Post("/intake-days/2026-12-05/food-entries", map[string]any{"mealTypeId": 1, "catalogKey": "off:gouda", "amount": 2, "unit": "porcja"})
	added := days.Post("/intake-days/2026-12-05/food-entries", map[string]any{
		"mealTypeId": 1, "amount": 2, "unit": "szt",
		"newFood": map[string]any{"name": "Jajko", "basis": "g", "macros": map[string]any{"calories": 140, "protein": 12, "carbs": 1, "fat": 10}, "portion": map[string]any{"name": "szt", "amount": 50}},
	})
	if added.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", added.Code, added.Body)
	}
	day := decodeDay(t, added.Body.String())
	entries := day.MealTypes[0].Entries
	if len(entries) != 2 || entries[0]["name"] != "Gouda" || entries[1]["name"] != "Jajko" {
		t.Fatalf("entries = %v, want Gouda and Jajko", entries)
	}
	for i, want := range []float64{7, 8} {
		if got := entries[i]["food"].(map[string]any)["foodId"]; got != want {
			t.Errorf("entry %d copies food %v, want %v", i, got, want)
		}
	}
	if day.Totals["calories"] != 280 {
		t.Errorf("40 g of Gouda and 100 g of Jajko = %v kcal, want 280", day.Totals["calories"])
	}
}

func TestAFoodEntryLocatesWhatIsWrongWithItsFood(t *testing.T) {
	days := serveDays(t)

	for _, tt := range []struct {
		food     map[string]any
		location string
	}{
		{map[string]any{"catalogKey": "off:gone"}, "catalogKey"},
		{map[string]any{"catalogKey": "off:incomplete"}, "catalogKey"},
		{map[string]any{"newFood": map[string]any{"name": " ", "basis": "g", "macros": map[string]any{"calories": 1, "protein": 0, "carbs": 0, "fat": 0}}}, "newFood.name"},
		{map[string]any{"foodId": 1, "catalogKey": "off:gouda"}, "foodId"},
		{map[string]any{}, "foodId"},
	} {
		body := map[string]any{"mealTypeId": 99, "amount": 1, "unit": "g"}
		for key, value := range tt.food {
			body[key] = value
		}
		got := days.Post("/intake-days/2026-12-05/food-entries", body)
		for _, location := range []string{tt.location, "mealTypeId"} {
			if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), `"location":"`+location+`"`) {
				t.Errorf("%v = %d %s, want a problem at %s", tt.food, got.Code, got.Body, location)
			}
		}
	}
}

// addOats puts a food per 100 g with a łyżka portion among meal prep's foods,
// as food 1.
func addOats(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, statement := range []string{
		`INSERT INTO mealprep_foods (name, basis, calories, protein, carbs, fat) VALUES ('Oats', 'g', 380, 13, 60, 7)`,
		`INSERT INTO mealprep_food_portions (food_id, position, name, amount) VALUES (1, 0, 'łyżka', 10), (1, 1, 'szklanka', 90)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
}

const oatsEntry = `{"id":1,"mealTypeId":1,"kind":"food","name":"Oats",` +
	`"food":{"foodId":1,"basis":"g","per100":{"calories":380,"protein":13,"carbs":60,"fat":7},` +
	`"portions":[{"name":"łyżka","amount":10},{"name":"szklanka","amount":90}],"amount":3,"unit":"łyżka"},` +
	`"macros":{"calories":114,"protein":3.9,"carbs":18,"fat":2.1}}`

func TestAFoodEntryIsAddedAsACopyOfTheFood(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)

	added := days.Post("/intake-days/2026-12-05/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 3, "unit": "ŁYŻKA"})
	if added.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", added.Code, added.Body)
	}
	if !strings.Contains(added.Body.String(), oatsEntry) {
		t.Errorf("day = %s, want the entry %s", added.Body, oatsEntry)
	}

	// Editing and then deleting the food leaves the entry as it was.
	for _, statement := range []string{
		`UPDATE mealprep_foods SET name = 'Porridge oats', calories = 1000`,
		`UPDATE mealprep_food_portions SET amount = 50`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if got := days.Get("/intake-days/2026-12-05"); !strings.Contains(got.Body.String(), oatsEntry) {
		t.Errorf("after editing the food, day = %s, want the entry unchanged", got.Body)
	}
	if _, err := db.Exec(`DELETE FROM mealprep_foods`); err != nil {
		t.Fatal(err)
	}
	if got := days.Get("/intake-days/2026-12-05"); !strings.Contains(got.Body.String(), oatsEntry) {
		t.Errorf("after deleting the food, day = %s, want the entry unchanged", got.Body)
	}
}

func TestAFoodEntryChangesItsAmountFromItsCopy(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)
	days.Post("/intake-days/2026-12-05/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 50, "unit": "g"})
	if _, err := db.Exec(`UPDATE mealprep_food_portions SET amount = 50`); err != nil {
		t.Fatal(err)
	}

	changed := days.Put("/intake-days/2026-12-05/food-entries/1", map[string]any{"amount": 0.5, "unit": "szklanka"})
	if changed.Code != http.StatusOK {
		t.Fatalf("change = %d %s", changed.Code, changed.Body)
	}
	day := decodeDay(t, changed.Body.String())
	entry := day.MealTypes[0].Entries[0]
	food := entry["food"].(map[string]any)
	if food["amount"] != 0.5 || food["unit"] != "szklanka" {
		t.Errorf("food = %v, want 0.5 szklanka", food)
	}
	if want := map[string]float64{"calories": 171, "protein": 5.8500000000000005, "carbs": 27, "fat": 3.15}; !equalTotals(day.Totals, want) {
		t.Errorf("totals = %v, want %v from the copied 90 g szklanka", day.Totals, want)
	}

	refused := days.Put("/intake-days/2026-12-05/food-entries/1", map[string]any{"amount": 0, "unit": "ml"})
	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("change to 0 ml = %d %s, want 422", refused.Code, refused.Body)
	}
	for _, location := range []string{"amount", "unit"} {
		if !strings.Contains(refused.Body.String(), `"location":"`+location+`"`) {
			t.Errorf("problems = %s, want one at %s", refused.Body, location)
		}
	}
}

func TestFoodAndCalorieEntriesAreChangedOnlyAsWhatTheyAre(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)
	days.Post("/intake-days/2026-12-05/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 50, "unit": "g"})
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Coffee", "calories": 30})

	if got := days.Put("/intake-days/2026-12-05/entries/1", map[string]any{"name": "Oats", "calories": 1}); got.Code != http.StatusNotFound {
		t.Errorf("calorie edit of a food entry = %d %s, want 404", got.Code, got.Body)
	}
	if got := days.Put("/intake-days/2026-12-05/food-entries/2", map[string]any{"amount": 1, "unit": "g"}); got.Code != http.StatusNotFound {
		t.Errorf("food edit of a calorie entry = %d %s, want 404", got.Code, got.Body)
	}
	if got := days.Put("/intake-days/2026-12-06/food-entries/1", map[string]any{"amount": 1, "unit": "g"}); got.Code != http.StatusNotFound {
		t.Errorf("food edit from another date = %d %s, want 404", got.Code, got.Body)
	}
	moved := days.Put("/intake-days/2026-12-05/entries/1/meal-type", map[string]any{"mealTypeId": 2})
	if moved.Code != http.StatusOK || len(decodeDay(t, moved.Body.String()).MealTypes[1].Entries) != 1 {
		t.Errorf("move a food entry = %d %s", moved.Code, moved.Body)
	}
	removed := days.Delete("/intake-days/2026-12-05/entries/1")
	if removed.Code != http.StatusOK || decodeDay(t, removed.Body.String()).Totals["calories"] != 30 {
		t.Errorf("remove a food entry = %d %s", removed.Code, removed.Body)
	}
}

func TestAFoodEntryNeedsAFoodAnAmountAndAUnitOfThatFood(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)

	unknown := days.Post("/intake-days/2026-12-05/food-entries", map[string]any{"mealTypeId": 99, "foodId": 42, "amount": 1, "unit": "g"})
	if unknown.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown food = %d %s, want 422", unknown.Code, unknown.Body)
	}
	for _, location := range []string{"foodId", "mealTypeId"} {
		if !strings.Contains(unknown.Body.String(), `"location":"`+location+`"`) {
			t.Errorf("problems = %s, want one at %s", unknown.Body, location)
		}
	}
	wrong := days.Post("/intake-days/2026-12-05/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "unit": "ml"})
	if wrong.Code != http.StatusUnprocessableEntity {
		t.Fatalf("no amount in ml = %d %s, want 422", wrong.Code, wrong.Body)
	}
	for _, problem := range []string{`"location":"amount"`, `"message":"Choose g or one of the food's portions.","location":"unit"`} {
		if !strings.Contains(wrong.Body.String(), problem) {
			t.Errorf("problems = %s, want %s", wrong.Body, problem)
		}
	}
}
