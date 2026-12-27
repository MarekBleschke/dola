package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

// 5% of 2000 kcal is 100 either side, protein may miss by 5 g and fat by 10 g.
var usualTolerances = domain.Tolerances{CaloriesPercent: 5, ProteinGrams: 5, FatGrams: 10}

var usualGoal = domain.Macros{Calories: 2000, Protein: 180, Carbs: 200, Fat: 70}

func TestEachValueIsJudgedAgainstItsGoalRange(t *testing.T) {
	calories := func(s domain.GoalStatus) domain.RangeStatus { return s.Calories }
	protein := func(s domain.GoalStatus) domain.RangeStatus { return s.Protein }
	fat := func(s domain.GoalStatus) domain.RangeStatus { return s.Fat }
	for _, c := range []struct {
		name  string
		eaten domain.Macros
		of    func(domain.GoalStatus) domain.RangeStatus
		want  domain.RangeStatus
	}{
		{"calories under the range", domain.Macros{Calories: 1899}, calories, domain.Below},
		{"calories on the lower edge", domain.Macros{Calories: 1900}, calories, domain.In},
		{"calories on the upper edge", domain.Macros{Calories: 2100}, calories, domain.In},
		{"calories over the range", domain.Macros{Calories: 2101}, calories, domain.Above},
		{"fat under the range", domain.Macros{Fat: 59.9}, fat, domain.Below},
		{"fat on the lower edge", domain.Macros{Fat: 60}, fat, domain.In},
		{"fat on the upper edge", domain.Macros{Fat: 80}, fat, domain.In},
		{"fat over the range", domain.Macros{Fat: 80.1}, fat, domain.Above},
		{"protein under the range", domain.Macros{Protein: 174.9}, protein, domain.Below},
		{"protein on the edge", domain.Macros{Protein: 175}, protein, domain.In},
		{"protein far over the goal", domain.Macros{Protein: 300}, protein, domain.In},
	} {
		if got := c.of(usualTolerances.Judge(c.eaten, usualGoal)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestASumThatMissesAnEdgeByItsLastDecimalIsOnIt(t *testing.T) {
	// Added one by one, as a day's entries are.
	sum := func(values ...float64) (total float64) {
		for _, v := range values {
			total += v
		}
		return total
	}
	under, over := sum(10.2, 21.9, 27.9), sum(24.6, 39.7, 15.7) // a hair off 60 and 80
	if under >= 60 || over <= 80 {
		t.Fatalf("sums = %v and %v, want them just outside 60 and 80", under, over)
	}
	for _, fat := range []float64{under, over} {
		if got := usualTolerances.Judge(domain.Macros{Fat: fat}, usualGoal).Fat; got != domain.In {
			t.Errorf("fat %v: %q, want in", fat, got)
		}
	}
}

func TestADayIsJudgedAgainstTheGoalInForceOnItsDate(t *testing.T) {
	versions := []domain.GoalVersion{{Start: "2026-12-01", Goal: domain.RegularGoal{SameEveryDay: &usualGoal}}}
	eaten := domain.Day{Date: "2026-12-05", Totals: domain.Macros{Calories: 2500, Protein: 180, Fat: 70}}

	regular := eaten.WithGoal(versions, nil, usualTolerances)
	oneDay := eaten.WithGoal(versions, &domain.Macros{Calories: 2500, Protein: 200, Fat: 70}, usualTolerances)

	if want := (domain.GoalStatus{Calories: domain.Above, Protein: domain.In, Fat: domain.In}); regular.Status == nil || *regular.Status != want {
		t.Errorf("status = %v, want %v", regular.Status, want)
	}
	if want := (domain.GoalStatus{Calories: domain.In, Protein: domain.Below, Fat: domain.In}); oneDay.Status == nil || *oneDay.Status != want {
		t.Errorf("status against the one-day goal = %v, want %v", oneDay.Status, want)
	}
}

func TestADayWithoutAGoalHasNoStatus(t *testing.T) {
	day := domain.Day{Date: "2026-12-05"}.WithGoal(nil, nil, usualTolerances)

	if day.Status != nil {
		t.Errorf("status = %v, want none", day.Status)
	}
}
