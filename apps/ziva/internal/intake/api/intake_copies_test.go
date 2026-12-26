package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// entryNames lists a day's entries as "meal type id:name", in order.
func entryNames(t *testing.T, body string) string {
	t.Helper()
	names := []string{}
	for _, group := range decodeDay(t, body).MealTypes {
		for _, entry := range group.Entries {
			names = append(names, fmt.Sprintf("%d:%v", group.MealTypeID, entry["name"]))
		}
	}
	return strings.Join(names, " ")
}

func TestAnIntakeDayIsCopiedAfterWhatIsOnTheTarget(t *testing.T) {
	days := serveDays(t)
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": "Toast", "calories": 200})
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 3, "name": "Soup", "calories": 300})
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": "Egg", "calories": 80})
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Coffee", "calories": 30})

	copied := days.Post("/intake-days/2026-12-05/day-copies", map[string]any{"fromDate": "2026-12-01"})

	if copied.Code != http.StatusCreated {
		t.Fatalf("copy = %d %s", copied.Code, copied.Body)
	}
	if got, want := entryNames(t, copied.Body.String()), "1:Coffee 1:Toast 1:Egg 3:Soup"; got != want {
		t.Errorf("target = %s, want %s", got, want)
	}
	if got, want := entryNames(t, days.Get("/intake-days/2026-12-01").Body.String()), "1:Toast 1:Egg 3:Soup"; got != want {
		t.Errorf("source = %s, want %s", got, want)
	}

	// The copies are entries of their own.
	days.Delete("/intake-days/2026-12-01/entries")
	if got, want := entryNames(t, days.Get("/intake-days/2026-12-05").Body.String()), "1:Coffee 1:Toast 1:Egg 3:Soup"; got != want {
		t.Errorf("target after clearing the source = %s, want %s", got, want)
	}
}

func TestAnIntakeMealIsCopiedToAnotherDateOrMealType(t *testing.T) {
	days := serveDays(t)
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 2, "name": "Soup", "calories": 300})
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": "Toast", "calories": 200})

	sameDay := days.Post("/intake-days/2026-12-01/meal-copies", map[string]any{"fromDate": "2026-12-01", "fromMealTypeId": 2, "mealTypeId": 3})
	if got, want := entryNames(t, sameDay.Body.String()), "1:Toast 2:Soup 3:Soup"; sameDay.Code != http.StatusCreated || got != want {
		t.Errorf("same day = %d %s, want %s", sameDay.Code, sameDay.Body, want)
	}
	otherDay := days.Post("/intake-days/2026-12-05/meal-copies", map[string]any{"fromDate": "2026-12-01", "fromMealTypeId": 2, "mealTypeId": 2})
	if got, want := entryNames(t, otherDay.Body.String()), "2:Soup"; otherDay.Code != http.StatusCreated || got != want {
		t.Errorf("other day = %d %s, want %s", otherDay.Code, otherDay.Body, want)
	}
}

func TestCopiedFoodEntriesKeepTheirValuesWhenTheFoodChanged(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)
	days.Post("/intake-days/2026-12-01/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 3, "unit": "łyżka"})
	if _, err := db.Exec(`UPDATE mealprep_foods SET name = 'Porridge oats', calories = 400`); err != nil {
		t.Fatal(err)
	}

	copied := days.Post("/intake-days/2026-12-05/day-copies", map[string]any{"fromDate": "2026-12-01"})

	want := strings.Replace(oatsEntry, `"id":1`, `"id":2`, 1)
	if copied.Code != http.StatusCreated || !strings.Contains(copied.Body.String(), want) {
		t.Errorf("copy = %d %s, want the entry %s", copied.Code, copied.Body, want)
	}
}

func TestCopiedPlanEntriesKeepThePlanNameRecipeMacrosAndMissingKcal(t *testing.T) {
	days, plans := serveDaysWithPlans(t)
	days.Post("/intake-days/2026-12-07/plan-day-copies", map[string]any{"planId": 7, "dayIndex": 0})
	plans.plans[0].Name = "Renamed"
	plans.plans[0].Days[0].Meals[0].Recipe.Macros = macrosOf(900, 1, 1, 1)

	copied := days.Post("/intake-days/2026-12-08/day-copies", map[string]any{"fromDate": "2026-12-07"})

	for _, want := range []string{
		strings.Replace(copiedChili, `"id":1`, `"id":3`, 1),
		strings.Replace(copiedPlaceholder, `"id":2`, `"id":4`, 1),
	} {
		if !strings.Contains(copied.Body.String(), want) {
			t.Errorf("copy = %d %s, want the entry %s", copied.Code, copied.Body, want)
		}
	}
}

func TestIntakeCopiesAreRefusedWithAReason(t *testing.T) {
	days := serveDays(t)
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": "Toast", "calories": 200})

	for name, test := range map[string]struct {
		path     string
		body     map[string]any
		location string
	}{
		"day onto itself":   {"/intake-days/2026-12-01/day-copies", map[string]any{"fromDate": "2026-12-01"}, "date"},
		"empty day":         {"/intake-days/2026-12-01/day-copies", map[string]any{"fromDate": "2026-12-02"}, "fromDate"},
		"no source date":    {"/intake-days/2026-12-05/day-copies", map[string]any{}, "fromDate"},
		"meal onto itself":  {"/intake-days/2026-12-01/meal-copies", map[string]any{"fromDate": "2026-12-01", "fromMealTypeId": 1, "mealTypeId": 1}, "date"},
		"empty meal":        {"/intake-days/2026-12-05/meal-copies", map[string]any{"fromDate": "2026-12-01", "fromMealTypeId": 2, "mealTypeId": 2}, "fromDate"},
		"unknown meal type": {"/intake-days/2026-12-05/meal-copies", map[string]any{"fromDate": "2026-12-01", "fromMealTypeId": 1, "mealTypeId": 99}, "mealTypeId"},
	} {
		got := days.Post(test.path, test.body)
		if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), `"location":"`+test.location+`"`) {
			t.Errorf("%s = %d %s, want 422 at %s", name, got.Code, got.Body, test.location)
		}
	}
	if got, want := entryNames(t, days.Get("/intake-days/2026-12-01").Body.String()), "1:Toast"; got != want {
		t.Errorf("source after refusals = %s, want %s", got, want)
	}
	if got := entryNames(t, days.Get("/intake-days/2026-12-05").Body.String()); got != "" {
		t.Errorf("target after refusals = %s, want nothing", got)
	}
}
