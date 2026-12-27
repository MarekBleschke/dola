package integration_test

import (
	"net/http"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

type dayRow struct {
	Date            string             `json:"date"`
	Totals          map[string]float64 `json:"totals"`
	GoalStatus      map[string]string  `json:"goalStatus"`
	MissingCalories bool               `json:"missingCalories"`
}

func TestOneIntakeDayIsReadInFull(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	ziva.Request(t, http.MethodPost, "/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Porridge", "calories": 400})

	var day struct {
		Date      string `json:"date"`
		MealTypes []struct {
			Entries []struct{ Name string } `json:"entries"`
		} `json:"mealTypes"`
	}
	testsupport.Run(t, ziva.BaseURL, "intake", "get", "2026-12-05").Decode(t, &day)
	if day.Date != "2026-12-05" || len(day.MealTypes) == 0 || len(day.MealTypes[0].Entries) != 1 || day.MealTypes[0].Entries[0].Name != "Porridge" {
		t.Errorf("day = %+v", day)
	}

	// A date that doesn't exist has the right form, so Ziva refuses it.
	testsupport.Run(t, ziva.BaseURL, "intake", "get", "2026-02-30").Fails(t, 1, "validation_failed")
}

func TestARangeOfIntakeDaysIsRead(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	ziva.Request(t, http.MethodPut, "/daily-goals/2026-12-01", map[string]any{"sameEveryDay": map[string]any{"calories": 2000, "protein": 100, "carbs": 200, "fat": 60}})
	ziva.Request(t, http.MethodPost, "/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Feast", "calories": 2600})

	var found struct {
		Days []dayRow `json:"days"`
	}
	testsupport.Run(t, ziva.BaseURL, "intake", "list", "--from", "2026-12-04", "--to", "2026-12-05").Decode(t, &found)
	if len(found.Days) != 2 || found.Days[0].Date != "2026-12-04" || found.Days[1].Totals["calories"] != 2600 || found.Days[1].GoalStatus["calories"] != "above" {
		t.Errorf("days = %+v", found.Days)
	}

	problem := testsupport.Run(t, ziva.BaseURL, "intake", "list", "--from", "2026-01-01", "--to", "2026-12-31").Fails(t, 1, "validation_failed")
	if len(problem.Errors) != 1 || problem.Errors[0].Message != "A range covers at most 92 days, and 2026-01-01 to 2026-12-31 is 365." {
		t.Errorf("a long range: %+v", problem)
	}
}
