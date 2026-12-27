package command_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

// keyedIntake is a server with a food, a recipe, a two-day plan and an intake
// day to add from.
type keyedIntake struct {
	*wired
	foodID, recipeID, planID, dayID, eatenID int64
}

func newKeyedIntake(t *testing.T) *keyedIntake {
	t.Helper()
	w := &keyedIntake{wired: newWiredWithCatalog(t)}
	var made struct{ ID int64 }
	w.json(http.MethodPost, "/foods", map[string]any{"name": "Oats", "basis": "g", "macros": oatMacros}, &made)
	w.foodID = made.ID
	w.json(http.MethodPost, "/recipes", map[string]any{"name": "Dal", "macroOverride": oatMacros}, &made)
	w.recipeID = made.ID
	w.json(http.MethodPost, "/plans", map[string]any{"name": "Prep week"}, &made)
	w.planID = made.ID
	var plan struct{ Days []struct{ ID int64 } }
	w.json(http.MethodPut, fmt.Sprintf("/plans/%d", w.planID), map[string]any{
		"revision": 1, "name": "Prep week", "cookOrder": []int64{w.recipeID},
		"days": []map[string]any{
			{"label": "Mon", "meals": []map[string]any{
				{"mealTypeId": 1, "recipeId": w.recipeID, "servings": 1},
				{"mealTypeId": 2, "recipeId": nil, "placeholderName": "Eat out", "servings": 1},
			}},
			{"label": "Tue", "meals": []map[string]any{{"mealTypeId": 1, "recipeId": w.recipeID, "servings": 2}}},
		},
	}, &plan)
	w.dayID = plan.Days[0].ID
	for _, name := range []string{"Coffee", "Toast"} {
		w.json(http.MethodPost, "/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": name, "calories": 30}, nil)
	}
	w.eatenID = w.entries("2026-12-01")[0]
	return w
}

var oatMacros = map[string]any{"calories": 380, "protein": 13, "carbs": 60, "fat": 7}

// entries returns the IDs of a date's entries.
func (w *keyedIntake) entries(date string) []int64 {
	w.t.Helper()
	var day struct {
		MealTypes []struct{ Entries []struct{ ID int64 } }
	}
	w.json(http.MethodGet, "/intake-days/"+date, nil, &day)
	ids := []int64{}
	for _, mealType := range day.MealTypes {
		for _, entry := range mealType.Entries {
			ids = append(ids, entry.ID)
		}
	}
	return ids
}

// added counts what is on the two dates that the tests add to.
func (w *keyedIntake) added() int {
	return len(w.entries("2026-12-05")) + len(w.entries("2026-12-06"))
}

// add posts body to a path of the date under key and requires the status.
func (w *keyedIntake) add(key, date, path string, body map[string]any, status int) map[string]any {
	w.t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		w.t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://localhost/api/intake-days/"+date+"/"+path, bytes.NewReader(encoded))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Request-Key", key)
	response := httptest.NewRecorder()
	w.server.ServeHTTP(response, request)
	if response.Code != status {
		w.t.Fatalf("POST %s answered %d, want %d: %s", path, response.Code, status, response.Body)
	}
	var answer map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
		w.t.Fatal(err)
	}
	return answer
}

func TestARepeatedIntakeAddAddsNothing(t *testing.T) {
	for name, add := range map[string]struct {
		path string
		body func(*keyedIntake) map[string]any
		// entries and foods are how many it adds.
		entries, foods int
	}{
		"calorie entry": {"entries", func(*keyedIntake) map[string]any {
			return map[string]any{"mealTypeId": 1, "name": "Bun", "calories": 200}
		}, 1, 0},
		"food": {"food-entries", func(w *keyedIntake) map[string]any {
			return map[string]any{"mealTypeId": 1, "foodId": w.foodID, "amount": 50, "unit": "g"}
		}, 1, 0},
		"Catalog product": {"food-entries", func(*keyedIntake) map[string]any {
			return map[string]any{"mealTypeId": 1, "catalogKey": "off:5901234123457", "amount": 20, "unit": "g"}
		}, 1, 1},
		"new food": {"food-entries", func(*keyedIntake) map[string]any {
			return map[string]any{"mealTypeId": 1, "amount": 20, "unit": "g", "newFood": map[string]any{"name": "Seeds", "basis": "g", "macros": oatMacros}}
		}, 1, 1},
		"recipe": {"recipe-entries", func(w *keyedIntake) map[string]any {
			return map[string]any{"mealTypeId": 1, "recipeId": w.recipeID, "servings": 1.5}
		}, 1, 0},
		"recent entry": {"recent-entries", func(w *keyedIntake) map[string]any {
			return map[string]any{"mealTypeId": 1, "entryId": w.eatenID}
		}, 1, 0},
		"intake day": {"day-copies", func(*keyedIntake) map[string]any {
			return map[string]any{"fromDate": "2026-12-01"}
		}, 2, 0},
		"intake meal": {"meal-copies", func(*keyedIntake) map[string]any {
			return map[string]any{"fromDate": "2026-12-01", "fromMealTypeId": 1, "mealTypeId": 2}
		}, 2, 0},
		"plan": {"plan-copies", func(w *keyedIntake) map[string]any {
			return map[string]any{"planId": w.planID}
		}, 3, 0},
		"plan day": {"plan-day-copies", func(w *keyedIntake) map[string]any {
			return map[string]any{"planId": w.planID, "dayId": w.dayID}
		}, 2, 0},
	} {
		t.Run(name, func(t *testing.T) {
			w := newKeyedIntake(t)
			body, foods := add.body(w), len(w.foods())+add.foods
			first := w.add("a", "2026-12-05", add.path, body, http.StatusCreated)
			repeated := w.add("a", "2026-12-05", add.path, body, http.StatusCreated)
			if !reflect.DeepEqual(first, repeated) {
				t.Errorf("the repeat returned %v, want the day as after the first: %v", repeated, first)
			}
			if got := w.added(); got != add.entries || len(w.foods()) != foods {
				t.Errorf("there are %d entries and %d foods, want %d and %d", got, len(w.foods()), add.entries, foods)
			}

			// The date is part of what was asked for.
			if problem := w.add("a", "2026-12-06", add.path, body, http.StatusConflict); problem["type"] != requestkeyapi.ReusedType {
				t.Errorf("another date answered %v, want the type %s", problem, requestkeyapi.ReusedType)
			}

			// As long as something it added is left, a repeat returns the day.
			for _, date := range []string{"2026-12-05", "2026-12-06"} {
				for _, id := range w.entries(date) {
					w.add("a", "2026-12-05", add.path, body, http.StatusCreated)
					w.json(http.MethodDelete, fmt.Sprintf("/intake-days/%s/entries/%d", date, id), nil, nil)
				}
			}
			if problem := w.add("a", "2026-12-05", add.path, body, http.StatusGone); problem["type"] != requestkeyapi.ResultDeletedType {
				t.Errorf("after the deletion it answered %v, want the type %s", problem, requestkeyapi.ResultDeletedType)
			}
			if got := w.added(); got != 0 {
				t.Errorf("there are %d entries after the deletion, want none", got)
			}
		})
	}
}

// A repeat finds what the first request made, whatever happened since to what
// it was made from.
func TestARepeatedIntakeAddNeedsNoSource(t *testing.T) {
	w := newKeyedIntake(t)
	copyDay := map[string]any{"fromDate": "2026-12-01"}
	addRecipe := map[string]any{"mealTypeId": 1, "recipeId": w.recipeID, "servings": 1}
	w.add("day", "2026-12-05", "day-copies", copyDay, http.StatusCreated)
	w.add("recipe", "2026-12-05", "recipe-entries", addRecipe, http.StatusCreated)
	w.json(http.MethodDelete, "/intake-days/2026-12-01/entries", nil, nil)
	w.json(http.MethodDelete, fmt.Sprintf("/recipes/%d", w.recipeID), nil, nil)

	w.add("day", "2026-12-05", "day-copies", copyDay, http.StatusCreated)
	w.add("recipe", "2026-12-05", "recipe-entries", addRecipe, http.StatusCreated)

	if got := w.added(); got != 3 {
		t.Errorf("there are %d entries, want 3", got)
	}
}

func TestARefusedIntakeAddLeavesNoKeyOrFoodBehind(t *testing.T) {
	w := newKeyedIntake(t)
	foods := len(w.foods())
	entry := map[string]any{"mealTypeId": 1, "unit": "g", "newFood": map[string]any{"name": "Seeds", "basis": "g", "macros": oatMacros}}
	// Without an amount, which is a problem of the entry and not of the food.
	w.add("a", "2026-12-05", "food-entries", entry, http.StatusUnprocessableEntity)
	w.add("a", "2026-12-05", "recipe-entries", map[string]any{"mealTypeId": 1, "recipeId": w.recipeID}, http.StatusUnprocessableEntity)
	if got := len(w.foods()); got != foods || w.added() != 0 {
		t.Errorf("there are %d foods and %d entries, want %d and none", got, w.added(), foods)
	}

	// Under a key that was kept, other content would be refused.
	entry["amount"] = 20
	w.add("a", "2026-12-05", "food-entries", entry, http.StatusCreated)
	entry["amount"] = 30
	w.add("a", "2026-12-05", "food-entries", entry, http.StatusConflict)
	w.add("a", "2026-12-05", "entries", map[string]any{"mealTypeId": 1, "name": "Bun", "calories": 200}, http.StatusConflict)
}

// A plan day without meals adds nothing, so there is nothing to find deleted.
func TestARepeatedCopyOfAnEmptyPlanDayReturnsTheDay(t *testing.T) {
	w := newKeyedIntake(t)
	w.json(http.MethodPut, fmt.Sprintf("/plans/%d", w.planID), map[string]any{
		"revision": 2, "name": "Prep week", "cookOrder": []int{}, "days": []map[string]any{{"label": "Mon", "meals": []any{}}},
	}, nil)
	for range 2 {
		w.add("a", "2026-12-05", "plan-copies", map[string]any{"planId": w.planID}, http.StatusCreated)
	}
}
