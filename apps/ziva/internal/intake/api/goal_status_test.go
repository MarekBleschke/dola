package api_test

import (
	"strings"
	"testing"
)

func TestADaySaysWhereCaloriesProteinAndFatAreAgainstTheirGoalRanges(t *testing.T) {
	days := serveDays(t)
	days.Put("/daily-goals/2026-12-01", sameEveryDay(map[string]any{"calories": 2000, "protein": 150, "carbs": 200, "fat": 60}))

	added := days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Feast", "calories": 2400, "protein": 100, "fat": 65})

	want := `"goalStatus":{"calories":"above","protein":"below","fat":"in"}`
	if !strings.Contains(added.Body.String(), want) {
		t.Errorf("day = %s, want %s", added.Body, want)
	}
}

func TestADaysStatusUsesItsOwnGoalAndTheTolerancesAsTheyAreNow(t *testing.T) {
	days := serveDays(t)
	days.Put("/daily-goals/2026-12-01", sameEveryDay(map[string]any{"calories": 2000, "protein": 150, "carbs": 200, "fat": 60}))
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Feast", "calories": 2400, "protein": 150, "fat": 60})

	oneDay := days.Put("/intake-days/2026-12-05/goal", map[string]any{"calories": 2600, "protein": 150, "carbs": 200, "fat": 60})
	if want := `"goalStatus":{"calories":"below","protein":"in","fat":"in"}`; !strings.Contains(oneDay.Body.String(), want) {
		t.Errorf("day with a one-day goal = %s, want %s", oneDay.Body, want)
	}

	days.Put("/goal-tolerances", map[string]any{"caloriesPercent": 10, "proteinGrams": 5, "fatGrams": 10})
	got := days.Get("/intake-days/2026-12-05")
	if want := `"goalStatus":{"calories":"in","protein":"in","fat":"in"}`; !strings.Contains(got.Body.String(), want) {
		t.Errorf("day after widening the ranges = %s, want %s", got.Body, want)
	}
}
