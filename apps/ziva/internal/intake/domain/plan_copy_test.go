package domain_test

import (
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

// prepWeek is a plan of two days: chili and a placeholder on day 1, and on day
// 2 a recipe whose macros are unknown.
var prepWeek = domain.Plan{ID: 7, Name: "Prep week", Days: []domain.PlanDay{
	{ID: 31, Label: "Mon", Meals: []domain.PlanMeal{
		{MealTypeID: lunch.ID, Recipe: &chili, Servings: 1.5},
		{MealTypeID: snack.ID, PlaceholderName: "Eat out", Servings: 1},
	}},
	{ID: 32, Label: "Tue", Meals: []domain.PlanMeal{
		{MealTypeID: breakfast.ID, Recipe: &mystery, Servings: 2},
	}},
}}

func TestCopyingAPlanDayMakesAnEntryForEachMealInTheSameMealType(t *testing.T) {
	got, ok := domain.CopyPlanDay(prepWeek, 31, "2026-12-07")
	if !ok {
		t.Fatal("day 1 of the plan wasn't copied")
	}

	want := []domain.Entry{
		{Date: "2026-12-07", MealTypeID: lunch.ID, PlanName: "Prep week", Recipe: &domain.RecipeEntry{
			RecipeID: 12, Name: "Chili", Servings: 1.5,
			PerServing: perServing(domain.Macros{Calories: 500, Protein: 30, Carbs: 40, Fat: 20}),
		}},
		{Date: "2026-12-07", MealTypeID: snack.ID, PlanName: "Prep week", Calorie: domain.CalorieEntry{Name: "Eat out"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}
	if got[0].Macros().Calories != 750 {
		t.Errorf("1.5 servings of chili = %v kcal, want 750", got[0].Macros().Calories)
	}
}

func TestACopiedPlaceholderIsACalorieEntryWithNoKcalThatWarns(t *testing.T) {
	got, _ := domain.CopyPlanDay(prepWeek, 31, "2026-12-07")

	placeholder := got[1]
	if placeholder.Kind() != domain.KindCalorie || placeholder.Calorie.Calories != nil {
		t.Fatalf("placeholder = %+v, want a calorie entry with no kcal", placeholder)
	}
	if placeholder.Name() != "Eat out" || placeholder.Macros() != (domain.Macros{}) {
		t.Errorf("placeholder = %q adding %+v, want Eat out adding nothing", placeholder.Name(), placeholder.Macros())
	}
	want := []string{"unknown_kcal calories: Eat out has no kcal yet, so it adds nothing. Type its kcal."}
	if got := warningsOf(placeholder); !reflect.DeepEqual(got, want) {
		t.Errorf("warnings = %v, want %v", got, want)
	}
}

func warningsOf(entry domain.Entry) []string {
	found := []string{}
	for _, warning := range entry.Warnings() {
		found = append(found, string(warning.Code)+" "+warning.Location+": "+warning.Message)
	}
	return found
}

func TestACopiedRecipeWithUnknownMacrosWarns(t *testing.T) {
	got, _ := domain.CopyPlanDay(prepWeek, 32, "2026-12-08")

	if len(got) != 1 || got[0].Recipe == nil || got[0].Recipe.Known() {
		t.Fatalf("entries = %+v, want one recipe entry with unknown macros", got)
	}
	if warnings := got[0].Warnings(); len(warnings) != 1 || warnings[0].Code != domain.CodeUnknownMacros {
		t.Errorf("warnings = %+v, want unknown_macros", warnings)
	}
}

func TestOnlyThePlansOwnDaysCanBeCopied(t *testing.T) {
	// 1 is a place in the plan, and no day's ID.
	for _, id := range []domain.PlanDayID{0, 1, 33} {
		if got, ok := domain.CopyPlanDay(prepWeek, id, "2026-12-07"); ok || got != nil {
			t.Errorf("CopyPlanDay(%d) = %+v, %v, want nothing", id, got, ok)
		}
	}
}

func TestCopiesShareNothingWithThePlan(t *testing.T) {
	got, _ := domain.CopyPlanDay(prepWeek, 31, "2026-12-07")

	chili.Macros.Calories = 900
	defer func() { chili.Macros.Calories = 500 }()
	if got[0].Recipe.PerServing.Calories != 500 {
		t.Errorf("the copy changed with the recipe: %+v", got[0].Recipe.PerServing)
	}
}

func TestCopyingAWholePlanPutsEachDayOnTheNextDate(t *testing.T) {
	got := domain.CopyPlan(prepWeek, "2026-12-31")

	var dates []domain.Date
	var names []string
	for _, entry := range got {
		dates = append(dates, entry.Date)
		names = append(names, entry.Name())
	}
	wantDates := []domain.Date{"2026-12-31", "2026-12-31", "2027-01-01"}
	wantNames := []string{"Chili", "Eat out", "Grandma's soup"}
	if !reflect.DeepEqual(dates, wantDates) || !reflect.DeepEqual(names, wantNames) {
		t.Errorf("copied %v on %v, want %v on %v", names, dates, wantNames, wantDates)
	}
}

func TestDatesCountOnOverMonthsLeapDaysAndClockChanges(t *testing.T) {
	for _, tc := range []struct {
		from domain.Date
		days int
		want domain.Date
	}{
		{"2026-12-05", 0, "2026-12-05"},
		{"2026-12-05", 1, "2026-12-06"},
		{"2028-02-28", 1, "2028-02-29"},
		{"2027-02-28", 1, "2027-03-01"},
		{"2026-03-28", 2, "2026-03-30"},
		{"2026-10-24", 7, "2026-10-31"},
		{"2026-12-28", 6, "2027-01-03"},
	} {
		if got := tc.from.AddDays(tc.days); got != tc.want {
			t.Errorf("%s + %d days = %s, want %s", tc.from, tc.days, got, tc.want)
		}
	}
}

func TestCopiesAreAddedAfterWhatIsAlreadyOnTheDay(t *testing.T) {
	eaten := calorieEntry(1, lunch, "Soup", 200, nil, nil, nil)
	copied, _ := domain.CopyPlanDay(prepWeek, 31, "2026-12-05")

	day := domain.AssembleDay("2026-12-05", []domain.MealType{breakfast, lunch, snack}, append([]domain.Entry{eaten}, copied...))

	var lunchNames []string
	for _, entry := range day.Groups[1].Entries {
		lunchNames = append(lunchNames, entry.Name())
	}
	if want := []string{"Soup", "Chili"}; !reflect.DeepEqual(lunchNames, want) {
		t.Errorf("lunch = %v, want %v", lunchNames, want)
	}
	if day.Totals.Calories != 950 {
		t.Errorf("day = %v kcal, want 950 (200 + 750)", day.Totals.Calories)
	}
}

func TestACopiedEntryTypedByHandKeepsItsPlanName(t *testing.T) {
	copied, _ := domain.CopyPlanDay(prepWeek, 32, "2026-12-08")

	typed, ok := copied[0].TypedByHand(domain.CalorieEntry{Name: "Grandma's soup", Calories: kcal(300)})
	if !ok || typed.PlanName != "Prep week" {
		t.Errorf("typed = %+v, %v, want the plan name kept", typed, ok)
	}
}
