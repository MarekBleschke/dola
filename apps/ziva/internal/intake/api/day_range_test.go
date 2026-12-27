package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestARangeHasARowForEveryDateFromTheFirstToTheLast(t *testing.T) {
	days := serveDays(t)
	days.Put("/daily-goals/2026-12-05", sameEveryDay(map[string]any{"calories": 2000, "protein": 150, "carbs": 200, "fat": 60}))
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Porridge", "calories": 400, "protein": 20, "carbs": 60, "fat": 8})
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 3, "name": "Feast", "calories": 2000, "protein": 100, "fat": 65})
	days.Put("/intake-days/2026-12-06/goal", map[string]any{"calories": 2500, "protein": 160, "carbs": 250, "fat": 70})
	days.Post("/intake-days/2026-12-08/entries", map[string]any{"mealTypeId": 1, "name": "Outside", "calories": 100})

	got := days.Get("/intake-days?from=2026-12-04&to=2026-12-07")

	const nothing = `"totals":{"calories":0,"protein":0,"carbs":0,"fat":0}`
	const regular = `"goal":{"calories":2000,"protein":150,"carbs":200,"fat":60},"oneDayGoal":false,"goalStatus":{"calories":"below","protein":"below","fat":"below"}`
	want := `{"days":[` +
		`{"date":"2026-12-04",` + nothing + `,"oneDayGoal":false,"missingCalories":false},` +
		`{"date":"2026-12-05","totals":{"calories":2400,"protein":120,"carbs":60,"fat":73},` +
		`"goal":{"calories":2000,"protein":150,"carbs":200,"fat":60},"oneDayGoal":false,` +
		`"goalStatus":{"calories":"above","protein":"below","fat":"above"},"missingCalories":false},` +
		`{"date":"2026-12-06",` + nothing + `,"goal":{"calories":2500,"protein":160,"carbs":250,"fat":70},"oneDayGoal":true,` +
		`"goalStatus":{"calories":"below","protein":"below","fat":"below"},"missingCalories":false},` +
		`{"date":"2026-12-07",` + nothing + `,` + regular + `,"missingCalories":false}]}` + "\n"
	if got.Code != http.StatusOK || got.Body.String() != want {
		t.Errorf("range = %d %s, want %s", got.Code, got.Body, want)
	}
}

func TestARowSaysWhetherAnEntryHasMissingCalories(t *testing.T) {
	days, _ := serveDaysWithRecipes(t)
	// Grandma's soup has unknown macros.
	days.Post("/intake-days/2026-12-05/recipe-entries", map[string]any{"mealTypeId": 2, "recipeId": 13, "servings": 1})
	days.Post("/intake-days/2026-12-06/recipe-entries", map[string]any{"mealTypeId": 2, "recipeId": 12, "servings": 1})

	got := days.Get("/intake-days?from=2026-12-05&to=2026-12-06")

	var body struct {
		Days []struct {
			Date            string `json:"date"`
			MissingCalories bool   `json:"missingCalories"`
		} `json:"days"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Days) != 2 || !body.Days[0].MissingCalories || body.Days[1].MissingCalories {
		t.Errorf("range = %s, want only the soup's day marked", got.Body)
	}
}

func TestARangeCoversAtMost92DaysAndDoesNotRunBackwards(t *testing.T) {
	days := serveDays(t)

	for query, days92 := range map[string]int{
		"from=2026-12-05&to=2026-12-05": 1,
		"from=2026-10-01&to=2026-12-31": 92,
	} {
		got := days.Get("/intake-days?" + query)
		if count := strings.Count(got.Body.String(), `"date"`); got.Code != http.StatusOK || count != days92 {
			t.Errorf("%s = %d with %d days, want %d", query, got.Code, count, days92)
		}
	}
	for query, message := range map[string]string{
		"from=2026-10-01&to=2027-01-01": "A range covers at most 92 days, and 2026-10-01 to 2027-01-01 is 93.",
		"from=0001-01-01&to=9999-12-31": "A range covers at most 92 days",
		"from=2026-12-06&to=2026-12-05": "The range ends before it starts: 2026-12-05 is earlier than 2026-12-06.",
		"from=2026-12-5&to=2026-12-05":  "Use a calendar date written as YYYY-MM-DD.",
		"from=2026-12-05&to=2026-02-30": "Use a calendar date written as YYYY-MM-DD.",
		"from=2026-12-05":               "to",
	} {
		got := days.Get("/intake-days?" + query)
		if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), message) {
			t.Errorf("%s = %d %s, want 422 saying %q", query, got.Code, got.Body, message)
		}
	}
}
