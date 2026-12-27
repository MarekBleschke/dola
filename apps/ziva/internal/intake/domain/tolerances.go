package domain

import (
	"math"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// Tolerances is how far from the Daily goal a value can be and still be in its
// Goal range.
type Tolerances struct {
	CaloriesPercent float64 // either side of the goal
	ProteinGrams    float64 // below the goal only
	FatGrams        float64 // either side of the goal
}

// DefaultTolerances apply until others are set.
var DefaultTolerances = Tolerances{CaloriesPercent: 5, ProteinGrams: 5, FatGrams: 10}

// Validate reports every tolerance that isn't a finite number of 0 or more.
// Locations are the field names.
func (t Tolerances) Validate() *diagnostics.Report[string] {
	report := &diagnostics.Report[string]{}
	for _, field := range []struct {
		location string
		value    float64
	}{{"caloriesPercent", t.CaloriesPercent}, {"proteinGrams", t.ProteinGrams}, {"fatGrams", t.FatGrams}} {
		if math.IsNaN(field.value) || !countable(field.value) {
			report.Fail(field.location, "Enter 0 or more.")
		}
	}
	return report
}

// RangeStatus says where an eaten value is against its Goal range.
type RangeStatus string

const (
	Below RangeStatus = "below"
	In    RangeStatus = "in"
	Above RangeStatus = "above"
)

// GoalStatus is the RangeStatus of each value of a Daily goal that has a Goal
// range. Carbs have none. Protein is never Above.
type GoalStatus struct {
	Calories RangeStatus
	Protein  RangeStatus
	Fat      RangeStatus
}

// Judge says where what was eaten is against the goal ranges around goal.
func (t Tolerances) Judge(eaten, goal Macros) GoalStatus {
	calories := goal.Calories * t.CaloriesPercent / 100
	return GoalStatus{
		Calories: judge(eaten.Calories, goal.Calories-calories, goal.Calories+calories),
		Protein:  judge(eaten.Protein, goal.Protein-t.ProteinGrams, math.Inf(1)),
		Fat:      judge(eaten.Fat, goal.Fat-t.FatGrams, goal.Fat+t.FatGrams),
	}
}

// judge places eaten against a range that includes its edges. Eaten values are
// sums of decimals, which land a hair off an exact edge.
func judge(eaten, lowest, highest float64) RangeStatus {
	const slack = 1e-6
	switch {
	case eaten < lowest-slack:
		return Below
	case eaten > highest+slack:
		return Above
	default:
		return In
	}
}
