package api_test

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

// fakePlans stands in for meal prep's plans.
type fakePlans struct {
	plans []domain.Plan
}

func (f *fakePlans) Plan(_ context.Context, id domain.PlanID) (domain.Plan, error) {
	for _, plan := range f.plans {
		if plan.ID == id {
			return plan, nil
		}
	}
	return domain.Plan{}, app.ErrPlanNotFound
}

// serveDaysWithPlans serves intake over a fresh database, reading plans from
// plans: Prep week (7) has chili for lunch and a placeholder snack on day 1,
// and Grandma's soup, whose macros are unknown, for breakfast on day 2. Empty
// (8) has no days.
func serveDaysWithPlans(t *testing.T) (humatest.TestAPI, *fakePlans) {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	chili := domain.Recipe{ID: 12, Name: "Chili", Macros: macrosOf(500, 30, 40, 20)}
	soup := domain.Recipe{ID: 13, Name: "Grandma's soup"}
	plans := &fakePlans{plans: []domain.Plan{
		{ID: 7, Name: "Prep week", Days: []domain.PlanDay{
			{ID: 31, Label: "Mon", Meals: []domain.PlanMeal{
				{MealTypeID: 2, Recipe: &chili, Servings: 1.5},
				{MealTypeID: 4, PlaceholderName: "Eat out", Servings: 1},
			}},
			{ID: 32, Label: "Tue", Meals: []domain.PlanMeal{{MealTypeID: 1, Recipe: &soup, Servings: 2}}},
		}},
		{ID: 8, Name: "Empty"},
	}}
	_, testAPI := humatest.New(t)
	days := app.NewDays(store.NewMealTypes(db), store.NewEntries(db), store.NewGoals(db), store.NewFoods(db), fakeFoodResolver{}, &fakeRecipes{}, noKeys)
	api.Register(testAPI, days, app.NewGoals(store.NewGoals(db)))
	api.RegisterPlanCopies(testAPI, app.NewPlanCopies(days, plans))
	return testAPI, plans
}

const (
	copiedChili = `{"id":1,"mealTypeId":2,"kind":"recipe","name":"Chili","planName":"Prep week",` +
		`"recipe":{"recipeId":12,"perServing":{"calories":500,"protein":30,"carbs":40,"fat":20},"servings":1.5},` +
		`"macros":{"calories":750,"protein":45,"carbs":60,"fat":30}}`
	copiedPlaceholder = `{"id":2,"mealTypeId":4,"kind":"calorie","name":"Eat out","planName":"Prep week",` +
		`"macros":{"calories":0,"protein":0,"carbs":0,"fat":0},` +
		`"warnings":[{"code":"unknown_kcal","message":"Eat out has no kcal yet, so it adds nothing. Type its kcal."}]}`
)

func TestAPlanDayIsCopiedOntoADate(t *testing.T) {
	days, plans := serveDaysWithPlans(t)

	copied := days.Post("/intake-days/2026-12-07/plan-day-copies", map[string]any{"planId": 7, "dayId": 31})
	if copied.Code != http.StatusCreated {
		t.Fatalf("copy = %d %s", copied.Code, copied.Body)
	}
	for _, want := range []string{copiedChili, copiedPlaceholder} {
		if !strings.Contains(copied.Body.String(), want) {
			t.Errorf("day = %s, want the entry %s", copied.Body, want)
		}
	}

	// Renaming the plan and changing its recipe leaves the copies as they were.
	plans.plans[0].Name = "Renamed"
	plans.plans[0].Days[0].Meals[0].Recipe.Macros = macrosOf(900, 1, 1, 1)
	if got := days.Get("/intake-days/2026-12-07"); !strings.Contains(got.Body.String(), copiedChili) {
		t.Errorf("after changing the plan, day = %s, want the entry unchanged", got.Body)
	}
}

func TestCopyingAddsToWhatIsAlreadyOnTheDay(t *testing.T) {
	days, _ := serveDaysWithPlans(t)
	days.Post("/intake-days/2026-12-07/entries", map[string]any{"mealTypeId": 2, "name": "Soup", "calories": 200})

	copied := days.Post("/intake-days/2026-12-07/plan-day-copies", map[string]any{"planId": 7, "dayId": 31})
	day := decodeDay(t, copied.Body.String())

	var lunch []string
	for _, entry := range day.MealTypes[1].Entries {
		lunch = append(lunch, entry["name"].(string))
	}
	if strings.Join(lunch, ", ") != "Soup, Chili" {
		t.Errorf("lunch = %v, want Soup then Chili", lunch)
	}
	if day.Totals["calories"] != 950 {
		t.Errorf("totals = %v, want 950 kcal", day.Totals)
	}

	again := decodeDay(t, days.Post("/intake-days/2026-12-07/plan-day-copies", map[string]any{"planId": 7, "dayId": 31}).Body.String())
	if len(again.MealTypes[1].Entries) != 3 || again.Totals["calories"] != 1700 {
		t.Errorf("copying again = %+v, want a second chili added", again)
	}
}

func TestAWholePlanIsCopiedOntoConsecutiveDates(t *testing.T) {
	days, _ := serveDaysWithPlans(t)

	copied := days.Post("/intake-days/2026-12-31/plan-copies", map[string]any{"planId": 7})
	if copied.Code != http.StatusCreated {
		t.Fatalf("copy = %d %s", copied.Code, copied.Body)
	}
	if first := decodeDay(t, copied.Body.String()); first.Date != "2026-12-31" || first.Totals["calories"] != 750 {
		t.Errorf("first day = %+v, want 2026-12-31 with the chili", first)
	}
	second := days.Get("/intake-days/2027-01-01")
	want := `"name":"Grandma's soup","planName":"Prep week","recipe":{"recipeId":13,"servings":2}`
	if !strings.Contains(second.Body.String(), want) || !strings.Contains(second.Body.String(), `"code":"unknown_macros"`) {
		t.Errorf("second day = %s, want the soup with a warning", second.Body)
	}
}

func TestCopyingNeedsAPlanAndOneOfItsDays(t *testing.T) {
	days, _ := serveDaysWithPlans(t)

	for _, tc := range []struct {
		path     string
		body     map[string]any
		location string
		message  string
	}{
		{"/intake-days/2026-12-07/plan-day-copies", map[string]any{"planId": 42, "dayId": 31}, "planId", "Choose a plan."},
		{"/intake-days/2026-12-07/plan-day-copies", map[string]any{"planId": 7, "dayId": 33}, "dayId", "Choose a day of the plan."},
		{"/intake-days/2026-12-07/plan-day-copies", map[string]any{"planId": 7}, "dayId", "Choose a day of the plan."},
		{"/intake-days/2026-12-07/plan-copies", map[string]any{"planId": 42}, "planId", "Choose a plan."},
		{"/intake-days/2026-12-07/plan-copies", map[string]any{"planId": 8}, "planId", "This plan has no days to copy."},
	} {
		got := days.Post(tc.path, tc.body)
		if got.Code != http.StatusUnprocessableEntity ||
			!strings.Contains(got.Body.String(), `"message":"`+tc.message+`","location":"`+tc.location+`"`) {
			t.Errorf("POST %s %v = %d %s, want 422 %q at %s", tc.path, tc.body, got.Code, got.Body, tc.message, tc.location)
		}
	}
	if got := days.Post("/intake-days/someday/plan-copies", map[string]any{"planId": 7}); got.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad date = %d %s, want 422", got.Code, got.Body)
	}
}

func TestACopiedRecipeTypedByHandKeepsItsPlanName(t *testing.T) {
	days, _ := serveDaysWithPlans(t)
	days.Post("/intake-days/2026-12-08/plan-day-copies", map[string]any{"planId": 7, "dayId": 32})

	typed := days.Post("/intake-days/2026-12-08/recipe-entries/1/calorie-entry", map[string]any{"name": "Grandma's soup", "calories": 300})
	if !strings.Contains(typed.Body.String(), `"kind":"calorie","name":"Grandma's soup","planName":"Prep week","calories":300`) {
		t.Errorf("day = %s, want the plan name kept", typed.Body)
	}
}

func TestACopiedPlaceholderIsFilledInByTypingItsKcal(t *testing.T) {
	days, _ := serveDaysWithPlans(t)
	days.Post("/intake-days/2026-12-07/plan-day-copies", map[string]any{"planId": 7, "dayId": 31})

	if still := days.Put("/intake-days/2026-12-07/entries/2", map[string]any{"name": "Eat out"}); still.Code != http.StatusUnprocessableEntity {
		t.Errorf("saving without kcal = %d %s, want 422", still.Code, still.Body)
	}
	filled := days.Put("/intake-days/2026-12-07/entries/2", map[string]any{"name": "Eat out", "calories": 650})

	want := `{"id":2,"mealTypeId":4,"kind":"calorie","name":"Eat out","planName":"Prep week","calories":650,` +
		`"macros":{"calories":650,"protein":0,"carbs":0,"fat":0}}`
	if !strings.Contains(filled.Body.String(), want) {
		t.Errorf("day = %s, want the entry %s", filled.Body, want)
	}
	if day := decodeDay(t, filled.Body.String()); day.Totals["calories"] != 1400 {
		t.Errorf("totals = %v, want 750 + 650 kcal", day.Totals)
	}
}
