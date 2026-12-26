package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func goalOf(t *testing.T, body string) map[string]any {
	t.Helper()
	var day struct {
		Goal      map[string]any `json:"goal"`
		Remaining map[string]any `json:"remaining"`
	}
	if err := json.Unmarshal([]byte(body), &day); err != nil {
		t.Fatal(err)
	}
	if (day.Goal == nil) != (day.Remaining == nil) {
		t.Errorf("goal %v and remaining %v come together", day.Goal, day.Remaining)
	}
	return day.Goal
}

func sameEveryDay(goal map[string]any) map[string]any {
	return map[string]any{"sameEveryDay": goal}
}

func kcal(calories float64) map[string]any {
	return map[string]any{"calories": calories, "protein": 150, "carbs": 200, "fat": 60}
}

// byWeekday is a goal of 2000 kcal on every weekday but the given ones.
func byWeekday(different map[string]map[string]any) map[string]any {
	week := map[string]any{}
	for _, day := range []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"} {
		week[day] = kcal(2000)
		if goal, ok := different[day]; ok {
			week[day] = goal
		}
	}
	return map[string]any{"byWeekday": week}
}

func TestAGoalByWeekdayGivesEachDateItsOwnWeekdaysValues(t *testing.T) {
	days := serveDays(t)
	// Wednesday 2 December 2026.
	set := days.Put("/daily-goals/2026-12-02", byWeekday(map[string]map[string]any{"monday": kcal(2100), "thursday": kcal(2600), "sunday": kcal(1800)}))
	if set.Code != http.StatusOK {
		t.Fatalf("set = %d %s", set.Code, set.Body)
	}

	for date, want := range map[string]float64{
		"2026-12-02": 2000, "2026-12-03": 2600, "2026-12-06": 1800, "2026-12-07": 2100, "2026-12-10": 2600, "2027-01-03": 1800,
	} {
		if goal := goalOf(t, days.Get("/intake-days/"+date).Body.String()); goal["calories"] != want {
			t.Errorf("goal on %s = %v, want %v kcal", date, goal, want)
		}
	}
}

func TestSettingTheGoalStartsAVersionThatDaysFromThenOnUse(t *testing.T) {
	days := serveDays(t)
	if got := days.Get("/daily-goals"); got.Code != http.StatusOK || got.Body.String() != "{\"versions\":[]}\n" {
		t.Fatalf("no goals = %d %s", got.Code, got.Body)
	}
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Toast", "calories": 200})

	set := days.Put("/daily-goals/2026-12-05", sameEveryDay(map[string]any{"calories": 2000, "protein": 150, "carbs": 200, "fat": 60}))
	if set.Code != http.StatusOK {
		t.Fatalf("set = %d %s", set.Code, set.Body)
	}
	days.Put("/daily-goals/2026-12-10", sameEveryDay(map[string]any{"calories": 2800, "protein": 180, "carbs": 330, "fat": 80}))

	early := days.Get("/intake-days/2026-12-05").Body.String()
	if goal := goalOf(t, early); goal["calories"] != 2000.0 {
		t.Errorf("goal on the 5th = %v", goal)
	}
	if !strings.Contains(early, `"remaining":{"calories":1800,"protein":150,"carbs":200,"fat":60}`) {
		t.Errorf("day = %s, want remaining after the toast", early)
	}
	if goal := goalOf(t, days.Get("/intake-days/2026-12-12").Body.String()); goal["calories"] != 2800.0 {
		t.Errorf("goal on the 12th = %v", goal)
	}
	if goal := goalOf(t, days.Get("/intake-days/2026-12-04").Body.String()); goal != nil {
		t.Errorf("goal before any goal = %v, want none", goal)
	}
	// Editing a past day later still uses the goal of its own date.
	edited := days.Put("/intake-days/2026-12-05/entries/1", map[string]any{"name": "Toast", "calories": 300}).Body.String()
	if goal := goalOf(t, edited); goal["calories"] != 2000.0 {
		t.Errorf("goal after editing a past day = %v", goal)
	}
}

func TestSettingTheGoalAgainOnTheSameDateReplacesIt(t *testing.T) {
	days := serveDays(t)
	days.Put("/daily-goals/2026-12-05", sameEveryDay(map[string]any{"calories": 2000, "protein": 1, "carbs": 1, "fat": 1}))
	days.Put("/daily-goals/2026-12-05", sameEveryDay(map[string]any{"calories": 2200, "protein": 1, "carbs": 1, "fat": 1}))

	got := days.Get("/daily-goals").Body.String()
	want := `{"versions":[{"start":"2026-12-05","sameEveryDay":{"calories":2200,"protein":1,"carbs":1,"fat":1}}]}` + "\n"
	if got != want {
		t.Errorf("goals = %s, want %s", got, want)
	}
}

func TestAWrongGoalIsRefusedWithEveryProblem(t *testing.T) {
	days := serveDays(t)

	refused := days.Put("/daily-goals/2026-12-05", sameEveryDay(map[string]any{"calories": -1, "protein": 1, "carbs": 1}))
	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("set = %d %s, want 422", refused.Code, refused.Body)
	}
	for _, location := range []string{"calories", "fat"} {
		if !strings.Contains(refused.Body.String(), `"location":"sameEveryDay.`+location+`"`) {
			t.Errorf("problems = %s, want one at %s", refused.Body, location)
		}
	}
	if bad := days.Put("/daily-goals/soon", sameEveryDay(map[string]any{"calories": 1, "protein": 1, "carbs": 1, "fat": 1})); bad.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad date = %d, want 422", bad.Code)
	}
}

func TestAGoalIsSetInExactlyOneWay(t *testing.T) {
	days := serveDays(t)
	both := byWeekday(nil)
	both["sameEveryDay"] = kcal(2000)

	for name, body := range map[string]map[string]any{"neither": {}, "both": both} {
		refused := days.Put("/daily-goals/2026-12-05", body)
		if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), "Set one goal for every day, or one for each weekday.") {
			t.Errorf("%s = %d %s, want 422 saying to choose one way", name, refused.Code, refused.Body)
		}
	}
}

func TestAGoalByWeekdayNeedsEveryValueOfEveryWeekday(t *testing.T) {
	days := serveDays(t)
	goal := byWeekday(map[string]map[string]any{"tuesday": {"calories": 2000, "protein": -1, "carbs": 200, "fat": 60}})
	delete(goal["byWeekday"].(map[string]any), "sunday")

	refused := days.Put("/daily-goals/2026-12-05", goal)
	var problem struct {
		Errors []struct {
			Location string `json:"location"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(refused.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	var locations []string
	for _, e := range problem.Errors {
		locations = append(locations, e.Location)
	}
	want := "byWeekday.tuesday.protein byWeekday.sunday.calories byWeekday.sunday.protein byWeekday.sunday.carbs byWeekday.sunday.fat"
	if got := strings.Join(locations, " "); refused.Code != http.StatusUnprocessableEntity || got != want {
		t.Errorf("refused = %d at %s, want 422 at %s", refused.Code, got, want)
	}
	if got := days.Get("/daily-goals").Body.String(); got != "{\"versions\":[]}\n" {
		t.Errorf("goals after a refusal = %s, want none", got)
	}
}

func TestSwitchingBetweenTheWaysLeavesEarlierDaysAlone(t *testing.T) {
	days := serveDays(t)
	days.Put("/daily-goals/2026-12-01", byWeekday(map[string]map[string]any{"monday": kcal(2500)}))
	// Wednesday 9 December: the same every day, replaced the same day by weekdays, then back.
	days.Put("/daily-goals/2026-12-09", sameEveryDay(kcal(2200)))
	days.Put("/daily-goals/2026-12-09", byWeekday(map[string]map[string]any{"monday": kcal(3000)}))
	set := days.Put("/daily-goals/2026-12-09", sameEveryDay(kcal(2300)))
	if want := `{"start":"2026-12-09","sameEveryDay":{"calories":2300,"protein":150,"carbs":200,"fat":60}}]}`; !strings.Contains(set.Body.String(), want) {
		t.Errorf("goals = %s, want the last %s", set.Body, want)
	}

	for date, want := range map[string]float64{"2026-12-07": 2500, "2026-12-08": 2000, "2026-12-09": 2300, "2026-12-14": 2300} {
		if goal := goalOf(t, days.Get("/intake-days/"+date).Body.String()); goal["calories"] != want {
			t.Errorf("goal on %s = %v, want %v kcal", date, goal, want)
		}
	}
}

func TestAOneDayGoalIsUsedOnItsDateOnly(t *testing.T) {
	days := serveDays(t)
	days.Put("/daily-goals/2026-12-01", byWeekday(map[string]map[string]any{"saturday": kcal(2500)}))

	set := days.Put("/intake-days/2026-12-12/goal", kcal(3500))
	if goal := goalOf(t, set.Body.String()); set.Code != http.StatusOK || goal["calories"] != 3500.0 || !strings.Contains(set.Body.String(), `"oneDayGoal":true`) {
		t.Fatalf("set = %d %s, want the day with its one-day goal", set.Code, set.Body)
	}
	for date, want := range map[string]float64{"2026-12-11": 2000, "2026-12-12": 3500, "2026-12-19": 2500} {
		if goal := goalOf(t, days.Get("/intake-days/"+date).Body.String()); goal["calories"] != want {
			t.Errorf("goal on %s = %v, want %v kcal", date, goal, want)
		}
	}
}

func TestAOneDayGoalOutlivesChangesToTheRegularGoalUntilItIsRemoved(t *testing.T) {
	days := serveDays(t)
	days.Put("/daily-goals/2026-12-01", sameEveryDay(kcal(2000)))
	days.Put("/intake-days/2026-12-12/goal", kcal(3500))
	days.Put("/daily-goals/2026-12-12", sameEveryDay(kcal(2200)))
	if goal := goalOf(t, days.Get("/intake-days/2026-12-12").Body.String()); goal["calories"] != 3500.0 {
		t.Errorf("goal after changing the regular one = %v, want the one-day goal", goal)
	}

	// Removing it twice is the same as once.
	for range 2 {
		removed := days.Delete("/intake-days/2026-12-12/goal")
		if goal := goalOf(t, removed.Body.String()); removed.Code != http.StatusOK || goal["calories"] != 2200.0 || !strings.Contains(removed.Body.String(), `"oneDayGoal":false`) {
			t.Errorf("removed = %d %s, want the day with its regular goal", removed.Code, removed.Body)
		}
	}
}

func TestAOneDayGoalNeedsNoRegularGoal(t *testing.T) {
	days := serveDays(t)
	days.Put("/intake-days/2026-11-20/goal", kcal(3000))
	days.Put("/intake-days/2026-11-20/goal", kcal(3100))
	if goal := goalOf(t, days.Get("/intake-days/2026-11-20").Body.String()); goal["calories"] != 3100.0 {
		t.Errorf("goal = %v, want the latest one-day goal", goal)
	}
	if goal := goalOf(t, days.Delete("/intake-days/2026-11-20/goal").Body.String()); goal != nil {
		t.Errorf("goal once removed = %v, want none", goal)
	}
}

func TestAWrongOneDayGoalIsRefused(t *testing.T) {
	days := serveDays(t)
	refused := days.Put("/intake-days/2026-12-05/goal", map[string]any{"calories": -1, "protein": 1, "carbs": 1})
	if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), `"location":"calories"`) || !strings.Contains(refused.Body.String(), `"location":"fat"`) {
		t.Errorf("wrong goal = %d %s, want 422 at calories and fat", refused.Code, refused.Body)
	}
	if bad := days.Put("/intake-days/soon/goal", kcal(2000)); bad.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad date = %d, want 422", bad.Code)
	}
}
