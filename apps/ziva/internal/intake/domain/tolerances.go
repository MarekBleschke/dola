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
