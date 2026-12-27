package integration_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

type goalValues struct{ Calories, Protein, Carbs, Fat float64 }

type goalVersions []struct {
	Start        string                `json:"start"`
	SameEveryDay *goalValues           `json:"sameEveryDay"`
	ByWeekday    map[string]goalValues `json:"byWeekday"`
}

type goalDay struct {
	Goal       *goalValues `json:"goal"`
	OneDayGoal bool        `json:"oneDayGoal"`
}

func readDay(t *testing.T, ziva *testsupport.Ziva, date string) goalDay {
	t.Helper()
	var day goalDay
	if err := json.Unmarshal(ziva.Request(t, "GET", "/intake-days/"+date, nil), &day); err != nil {
		t.Fatal(err)
	}
	return day
}

func TestTheRegularGoalIsSetAndListed(t *testing.T) {
	ziva := testsupport.StartZiva(t)

	testsupport.RunJSON(t, ziva.BaseURL, `{"sameEveryDay":{"calories":2000,"protein":100,"carbs":200,"fat":60}}`, "goals", "set", "--from", "2026-12-01").Decode(t, new(goalVersions))
	var set goalVersions
	week := `{"byWeekday":{`
	for index, day := range []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"} {
		if index > 0 {
			week += ","
		}
		week += `"` + day + `":{"calories":2200,"protein":110,"carbs":220,"fat":70}`
	}
	testsupport.RunJSON(t, ziva.BaseURL, week+`}}`, "goals", "set", "--from", "2026-12-07").Decode(t, &set)

	var goals goalVersions
	testsupport.Run(t, ziva.BaseURL, "goals", "list").Decode(t, &goals)
	if len(goals) != 2 || goals[0].SameEveryDay == nil || goals[0].SameEveryDay.Calories != 2000 || goals[1].ByWeekday["friday"].Fat != 70 {
		t.Errorf("goals = %+v", goals)
	}
	if !reflect.DeepEqual(set, goals) {
		t.Errorf("goals set returned %+v, want every version as goals list has them: %+v", set, goals)
	}

	problem := testsupport.RunJSON(t, ziva.BaseURL, `{"sameEveryDay":{"calories":2000}}`, "goals", "set", "--from", "2026-12-01").Fails(t, 1, "validation_failed")
	if len(problem.Errors) != 3 {
		t.Errorf("an incomplete goal: %+v", problem)
	}
}

func TestAOneDayGoalIsSetAndRemoved(t *testing.T) {
	ziva := testsupport.StartZiva(t)

	set := []string{"goals", "set-day", "2026-12-05", "--calories", "2500", "--protein", "120.5", "--carbs", "250", "--fat", "0"}
	testsupport.Run(t, ziva.BaseURL, set...).Object(t)
	if day := readDay(t, ziva, "2026-12-05"); !day.OneDayGoal || *day.Goal != (goalValues{2500, 120.5, 250, 0}) {
		t.Errorf("after set-day: %+v", day)
	}
	problem := testsupport.Run(t, ziva.BaseURL, "goals", "set-day", "2026-12-05", "--calories", "-1", "--protein", "1", "--carbs", "1", "--fat", "1").Fails(t, 1, "validation_failed")
	if len(problem.Errors) != 1 || problem.Errors[0].Location != "calories" {
		t.Errorf("a negative goal: %+v", problem)
	}

	removed := testsupport.Run(t, ziva.BaseURL, "goals", "remove-day", "2026-12-05").Object(t)
	if day := readDay(t, ziva, "2026-12-05"); day.OneDayGoal || day.Goal != nil || removed["oneDayGoal"] != false {
		t.Errorf("after remove-day: %+v", day)
	}
	testsupport.Run(t, ziva.BaseURL, "goals", "remove-day", "2026-02-30").Fails(t, 1, "validation_failed")
}

func TestTolerancesAreReadAndSet(t *testing.T) {
	ziva := testsupport.StartZiva(t)

	if got := testsupport.Run(t, ziva.BaseURL, "goals", "get-tolerances").Object(t); got["caloriesPercent"] != 5.0 {
		t.Errorf("tolerances before any are set: %v", got)
	}
	testsupport.Run(t, ziva.BaseURL, "goals", "set-tolerances", "--calories-percent", "7.5", "--protein-grams", "10", "--fat-grams", "12").Object(t)
	got := testsupport.Run(t, ziva.BaseURL, "goals", "get-tolerances").Object(t)
	if got["caloriesPercent"] != 7.5 || got["proteinGrams"] != 10.0 || got["fatGrams"] != 12.0 {
		t.Errorf("tolerances = %v", got)
	}
	testsupport.Run(t, ziva.BaseURL, "goals", "set-tolerances", "--calories-percent", "-1", "--protein-grams", "10", "--fat-grams", "12").Fails(t, 1, "validation_failed")
}
