package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

func sameEveryDay(goal domain.Macros) domain.RegularGoal {
	return domain.RegularGoal{SameEveryDay: &goal}
}

var (
	cutting = domain.GoalVersion{Start: "2026-12-01", Goal: sameEveryDay(domain.Macros{Calories: 2000, Protein: 150, Carbs: 200, Fat: 60})}
	bulking = domain.GoalVersion{Start: "2026-12-10", Goal: sameEveryDay(domain.Macros{Calories: 2800, Protein: 180, Carbs: 330, Fat: 80})}
)

func TestADayUsesTheLatestGoalStartingOnOrBeforeIt(t *testing.T) {
	versions := []domain.GoalVersion{bulking, cutting}
	for date, want := range map[domain.Date]domain.Macros{
		"2026-12-01": *cutting.Goal.SameEveryDay,
		"2026-12-09": *cutting.Goal.SameEveryDay,
		"2026-12-10": *bulking.Goal.SameEveryDay,
		"2027-01-01": *bulking.Goal.SameEveryDay,
	} {
		got, ok := domain.GoalOn(versions, date)
		if !ok || got != want {
			t.Errorf("goal on %s = %v %v, want %v", date, got, ok, want)
		}
	}
}

func TestADayBeforeAnyGoalHasNone(t *testing.T) {
	if got, ok := domain.GoalOn([]domain.GoalVersion{cutting}, "2026-11-30"); ok {
		t.Errorf("goal on 2026-11-30 = %v, want none", got)
	}
	if _, ok := domain.GoalOn(nil, "2026-12-05"); ok {
		t.Error("goal with no versions, want none")
	}
}

func TestADayShowsWhatRemainsOfItsGoalAndGoesNegativeWhenOver(t *testing.T) {
	entries := []domain.Entry{calorieEntry(1, breakfast, "Feast", 2100, grams(100), grams(250), grams(10))}
	day := domain.AssembleDay("2026-12-05", []domain.MealType{breakfast}, entries).WithGoal([]domain.GoalVersion{cutting}, nil, domain.DefaultTolerances)

	if day.Goal == nil || *day.Goal != *cutting.Goal.SameEveryDay {
		t.Fatalf("goal = %v, want %v", day.Goal, cutting.Goal)
	}
	want := domain.Macros{Calories: -100, Protein: 50, Carbs: -50, Fat: 50}
	if day.Remaining == nil || *day.Remaining != want {
		t.Errorf("remaining = %v, want %v", day.Remaining, want)
	}
}

func TestADayWithoutAGoalShowsTotalsOnly(t *testing.T) {
	day := domain.AssembleDay("2026-11-30", []domain.MealType{breakfast}, nil).WithGoal([]domain.GoalVersion{cutting}, nil, domain.DefaultTolerances)
	if day.Goal != nil || day.Remaining != nil {
		t.Errorf("goal %v remaining %v, want none", day.Goal, day.Remaining)
	}
}

func TestAGoalNeedsFourValuesOfZeroOrMore(t *testing.T) {
	if report := cutting.Goal.Validate(); report.HasErrors() {
		t.Errorf("valid goal refused: %v", report.Errors())
	}
	report := sameEveryDay(domain.Macros{Calories: -1, Protein: 1, Carbs: 1, Fat: -5}).Validate()
	var locations []string
	for _, problem := range report.Errors() {
		locations = append(locations, problem.Location)
	}
	if len(locations) != 2 || locations[0] != "sameEveryDay.calories" || locations[1] != "sameEveryDay.fat" {
		t.Errorf("problems at %v, want calories and fat", locations)
	}
}

func TestAGoalByWeekdayFollowsTheCalendar(t *testing.T) {
	// Each weekday's kcal is its place in the week: 1 for Monday to 7 for Sunday.
	var week domain.Week
	for i := range week {
		week[i].Calories = float64(i + 1)
	}
	// It starts on a Thursday, and another goal follows on a Wednesday.
	versions := []domain.GoalVersion{
		{Start: "2026-12-31", Goal: domain.RegularGoal{ByWeekday: &week}},
		{Start: "2028-03-08", Goal: cutting.Goal},
	}
	for date, want := range map[domain.Date]float64{
		"2026-12-31": 4, "2027-01-01": 5, "2027-01-03": 7, "2027-01-04": 1,
		"2028-02-29": 2, "2028-03-07": 2, "2028-03-08": 2000,
	} {
		if got, ok := domain.GoalOn(versions, date); !ok || got.Calories != want {
			t.Errorf("goal on %s = %v %v, want %v kcal", date, got, ok, want)
		}
	}
}
