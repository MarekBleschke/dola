package command_test

import (
	"net/http"
	"reflect"
	"testing"
)

type copiedEntry struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	PlanName string `json:"planName"`
	Recipe   *struct {
		PerServing map[string]float64 `json:"perServing"`
		Servings   float64            `json:"servings"`
	} `json:"recipe"`
}

type copiedDay struct {
	Date      string `json:"date"`
	MealTypes []struct {
		Name    string        `json:"name"`
		Entries []copiedEntry `json:"entries"`
	} `json:"mealTypes"`
}

// Intake copies a plan as meal prep has it: its meals in meal-type order, and
// each recipe's effective macros per serving.
func TestIntakeCopiesPlansWithTheirRecipesEffectiveMacros(t *testing.T) {
	w := newWired(t)
	var oats struct {
		ID int64 `json:"id"`
	}
	w.json(http.MethodPost, "/foods", map[string]any{
		"name": "Płatki owsiane", "basis": "g",
		"macros": map[string]any{"calories": 380, "protein": 13, "carbs": 60, "fat": 7},
	}, &oats)
	w.json(http.MethodPost, "/recipes", map[string]any{
		"name": "Owsianka", "servings": 2,
		"ingredients": []map[string]any{{"amount": 100, "unit": "g", "name": "płatki", "foodId": oats.ID}},
	}, nil)
	var plan struct {
		ID int64 `json:"id"`
	}
	w.json(http.MethodPost, "/plans", map[string]any{"name": "Prep week"}, &plan)
	var saved struct {
		Days []struct {
			ID int64 `json:"id"`
		} `json:"days"`
	}
	w.json(http.MethodPut, "/plans/1", map[string]any{
		"revision": 1, "name": "Prep week", "cookOrder": []int{},
		"days": []map[string]any{
			{"label": "Mon", "meals": []map[string]any{
				{"mealTypeId": 4, "recipeId": nil, "placeholderName": "Apple", "servings": 1},
				{"mealTypeId": 1, "recipeId": 1, "servings": 1.5},
			}},
			{"label": "Tue", "meals": []map[string]any{{"mealTypeId": 1, "recipeId": nil, "placeholderName": "Toast", "servings": 1}}},
		},
	}, &saved)

	var day copiedDay
	w.json(http.MethodPost, "/intake-days/2026-12-07/plan-copies", map[string]any{"planId": plan.ID}, &day)

	breakfast := day.MealTypes[0].Entries
	if len(breakfast) != 1 || breakfast[0].Name != "Owsianka" || breakfast[0].PlanName != "Prep week" ||
		!reflect.DeepEqual(breakfast[0].Recipe.PerServing, map[string]float64{"calories": 190, "protein": 6.5, "carbs": 30, "fat": 3.5}) {
		t.Errorf("breakfast = %+v, want owsianka with its computed macros", breakfast)
	}
	snack := day.MealTypes[3].Entries
	if len(snack) != 1 || snack[0].Name != "Apple" || snack[0].Kind != "calorie" || snack[0].PlanName != "Prep week" {
		t.Errorf("snack = %+v, want the Apple placeholder as a calorie entry", snack)
	}

	w.json(http.MethodPost, "/intake-days/2026-12-20/plan-day-copies", map[string]any{"planId": plan.ID, "dayId": saved.Days[1].ID}, &day)
	if tuesday := day.MealTypes[0].Entries; len(tuesday) != 1 || tuesday[0].Name != "Toast" {
		t.Errorf("breakfast copied from Tuesday = %+v, want the Toast placeholder", tuesday)
	}
}
