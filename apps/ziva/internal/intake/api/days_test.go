package api_test

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// noKeys goes for requests without a request key, which never reach the store.
// internal/command tests the keys with every module's real stores.
var noKeys = requestkeys.New(nil, nil)

// serveDays serves intake over a fresh database, which holds the seeded meal
// types Breakfast (1), Lunch (2), Dinner (3) and Snack (4).
func serveDays(t *testing.T) humatest.TestAPI {
	t.Helper()
	testAPI, _ := serveDaysOver(t)
	return testAPI
}

// serveDaysOver also returns the database, for tests that need meal prep's
// foods in it.
func serveDaysOver(t *testing.T) (humatest.TestAPI, *sql.DB) {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, testAPI := humatest.New(t)
	days := app.NewDays(store.NewMealTypes(db), store.NewEntries(db), store.NewGoals(db), store.NewFoods(db), fakeFoodResolver{}, &fakeRecipes{}, noKeys)
	api.Register(testAPI, days, app.NewGoals(store.NewGoals(db)))
	return testAPI, db
}

const emptyDay = `{"date":"2026-12-05","mealTypes":[` +
	`{"mealTypeId":1,"name":"Breakfast","entries":[],"totals":{"calories":0,"protein":0,"carbs":0,"fat":0}},` +
	`{"mealTypeId":2,"name":"Lunch","entries":[],"totals":{"calories":0,"protein":0,"carbs":0,"fat":0}},` +
	`{"mealTypeId":3,"name":"Dinner","entries":[],"totals":{"calories":0,"protein":0,"carbs":0,"fat":0}},` +
	`{"mealTypeId":4,"name":"Snack","entries":[],"totals":{"calories":0,"protein":0,"carbs":0,"fat":0}}],` +
	`"totals":{"calories":0,"protein":0,"carbs":0,"fat":0},"oneDayGoal":false}` + "\n"

func TestAnUntouchedDayHasEveryMealTypeAndNothingEaten(t *testing.T) {
	days := serveDays(t)

	got := days.Get("/intake-days/2026-12-05")
	if got.Code != http.StatusOK || got.Body.String() != emptyDay {
		t.Errorf("day = %d %s, want %s", got.Code, got.Body, emptyDay)
	}
}

type dayBody struct {
	Date      string `json:"date"`
	MealTypes []struct {
		MealTypeID int64            `json:"mealTypeId"`
		Name       string           `json:"name"`
		Entries    []map[string]any `json:"entries"`
		Totals     map[string]float64
	} `json:"mealTypes"`
	Totals map[string]float64 `json:"totals"`
}

func decodeDay(t *testing.T, body string) dayBody {
	t.Helper()
	var day dayBody
	if err := json.Unmarshal([]byte(body), &day); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
	return day
}

func TestCalorieEntriesAreAddedEditedMovedAndRemoved(t *testing.T) {
	days := serveDays(t)

	added := days.Post("/intake-days/2026-12-05/entries", map[string]any{
		"mealTypeId": 1, "name": " Porridge ", "calories": 350, "protein": 12,
	})
	if added.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", added.Code, added.Body)
	}
	wantBreakfast := `{"mealTypeId":1,"name":"Breakfast","entries":[` +
		`{"id":1,"mealTypeId":1,"kind":"calorie","name":"Porridge","calories":350,"protein":12,` +
		`"macros":{"calories":350,"protein":12,"carbs":0,"fat":0}}],` +
		`"totals":{"calories":350,"protein":12,"carbs":0,"fat":0}}`
	if !strings.Contains(added.Body.String(), wantBreakfast) {
		t.Errorf("add body = %s, want breakfast %s", added.Body, wantBreakfast)
	}
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 2, "name": "Pasta", "calories": 800, "carbs": 100, "fat": 20})

	edited := days.Put("/intake-days/2026-12-05/entries/1", map[string]any{"name": "Big porridge", "calories": 500, "carbs": 80})
	if edited.Code != http.StatusOK {
		t.Fatalf("edit = %d %s", edited.Code, edited.Body)
	}
	day := decodeDay(t, edited.Body.String())
	entry := day.MealTypes[0].Entries[0]
	if entry["name"] != "Big porridge" || entry["calories"] != 500.0 || entry["carbs"] != 80.0 || entry["protein"] != nil {
		t.Errorf("edited entry = %v", entry)
	}
	if want := map[string]float64{"calories": 1300, "protein": 0, "carbs": 180, "fat": 20}; !equalTotals(day.Totals, want) {
		t.Errorf("day totals = %v, want %v", day.Totals, want)
	}

	moved := days.Put("/intake-days/2026-12-05/entries/1/meal-type", map[string]any{"mealTypeId": 4})
	if moved.Code != http.StatusOK {
		t.Fatalf("move = %d %s", moved.Code, moved.Body)
	}
	day = decodeDay(t, moved.Body.String())
	if len(day.MealTypes[0].Entries) != 0 || len(day.MealTypes[3].Entries) != 1 || day.MealTypes[3].Entries[0]["mealTypeId"] != 4.0 {
		t.Errorf("after move = %s", moved.Body)
	}
	if day.MealTypes[3].Totals["calories"] != 500 {
		t.Errorf("snack totals = %v", day.MealTypes[3].Totals)
	}

	removed := days.Delete("/intake-days/2026-12-05/entries/1")
	if removed.Code != http.StatusOK {
		t.Fatalf("remove = %d %s", removed.Code, removed.Body)
	}
	day = decodeDay(t, removed.Body.String())
	if len(day.MealTypes[3].Entries) != 0 || day.Totals["calories"] != 800 {
		t.Errorf("after remove = %s", removed.Body)
	}
}

func TestClearingADayRemovesEveryEntryOnItAndNoOtherDay(t *testing.T) {
	days := serveDays(t)
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Porridge", "calories": 350})
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 3, "name": "Pasta", "calories": 800})
	days.Post("/intake-days/2026-12-06/entries", map[string]any{"mealTypeId": 1, "name": "Toast", "calories": 200})

	cleared := days.Delete("/intake-days/2026-12-05/entries")
	if cleared.Code != http.StatusOK || cleared.Body.String() != emptyDay {
		t.Errorf("clear = %d %s, want %s", cleared.Code, cleared.Body, emptyDay)
	}
	if again := days.Delete("/intake-days/2026-12-05/entries"); again.Code != http.StatusOK || again.Body.String() != emptyDay {
		t.Errorf("clearing an empty day = %d %s", again.Code, again.Body)
	}
	next := decodeDay(t, days.Get("/intake-days/2026-12-06").Body.String())
	if next.Totals["calories"] != 200 {
		t.Errorf("the next day = %v, want its 200 kcal kept", next.Totals)
	}
	if invalid := days.Delete("/intake-days/2026-02-30/entries"); invalid.Code != http.StatusUnprocessableEntity {
		t.Errorf("clearing an invalid date = %d", invalid.Code)
	}
}

func equalTotals(got, want map[string]float64) bool {
	for key, value := range want {
		if got[key] != value {
			return false
		}
	}
	return len(got) == len(want)
}

func TestEntriesBelongToTheirDate(t *testing.T) {
	days := serveDays(t)
	days.Post("/intake-days/2026-12-04/entries", map[string]any{"mealTypeId": 1, "name": "Toast", "calories": 200})

	if got := days.Get("/intake-days/2026-12-05"); got.Body.String() != emptyDay {
		t.Errorf("next day = %s, want it empty", got.Body)
	}
	for name, code := range map[string]int{
		"edit":   days.Put("/intake-days/2026-12-05/entries/1", map[string]any{"name": "Toast", "calories": 1}).Code,
		"move":   days.Put("/intake-days/2026-12-05/entries/1/meal-type", map[string]any{"mealTypeId": 2}).Code,
		"remove": days.Delete("/intake-days/2026-12-05/entries/1").Code,
	} {
		if code != http.StatusNotFound {
			t.Errorf("%s from another date = %d, want 404", name, code)
		}
	}
	day := days.Get("/intake-days/2026-12-04")
	if !strings.Contains(day.Body.String(), `"name":"Toast","calories":200`) {
		t.Errorf("own day = %s, want the toast unchanged", day.Body)
	}
}

func TestAWrongEntryIsRefusedWithEveryProblem(t *testing.T) {
	days := serveDays(t)

	refused := days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 99, "name": " ", "fat": -1})
	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("add = %d %s, want 422", refused.Code, refused.Body)
	}
	for _, location := range []string{"name", "calories", "fat", "mealTypeId"} {
		if !strings.Contains(refused.Body.String(), `"location":"`+location+`"`) {
			t.Errorf("problems = %s, want one at %s", refused.Body, location)
		}
	}
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Toast", "calories": 200})
	if moved := days.Put("/intake-days/2026-12-05/entries/1/meal-type", map[string]any{"mealTypeId": 99}); moved.Code != http.StatusUnprocessableEntity {
		t.Errorf("move to an unknown meal type = %d %s, want 422", moved.Code, moved.Body)
	}
}

func TestADateMustBeACalendarDate(t *testing.T) {
	days := serveDays(t)

	for _, path := range []string{"/intake-days/2026-02-30", "/intake-days/today"} {
		if got := days.Get(path); got.Code != http.StatusUnprocessableEntity {
			t.Errorf("GET %s = %d %s, want 422", path, got.Code, got.Body)
		}
	}
}
