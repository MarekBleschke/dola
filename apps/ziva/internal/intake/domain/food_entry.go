package domain

import (
	"math"
	"slices"
	"strings"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// FoodID names one of the user's foods. Ids of deleted foods are never reused.
type FoodID int64

// Food is a food as intake reads it, to copy into a food entry.
type Food struct {
	ID   FoodID
	Name string
	// Basis is "g" or "ml": Macros are per 100 of it, and portions are in it.
	Basis  string
	Macros Macros
	// Portions are named measures in the basis unit.
	Portions []Portion
}

// Portion is a named measure of a food, such as "łyżka" = 10 g.
type Portion struct {
	Name string
	// Amount is in the food's basis unit.
	Amount float64
}

// FoodEntry is a food eaten in some amount. It holds a copy of the food as it
// was when the entry was made, and only that copy counts: editing or deleting
// the food later never changes the entry.
type FoodEntry struct {
	// FoodID is a plain reference to the food it was copied from, 0 for none.
	// It is never used to recompute anything.
	FoodID FoodID
	Name   string
	Basis  string
	// Per100 are the copied macros per 100 of Basis.
	Per100 Macros
	// Portions are the food's portions as copied, never nil.
	Portions []Portion
	// Amount is in Unit.
	Amount float64
	// Unit is Basis or the name of one of Portions.
	Unit string
}

// NewFoodEntry copies food into an entry of amount in unit.
func NewFoodEntry(food Food, amount float64, unit string) FoodEntry {
	portions := slices.Clone(food.Portions)
	if portions == nil {
		portions = []Portion{}
	}
	entry := FoodEntry{FoodID: food.ID, Name: food.Name, Basis: food.Basis, Per100: food.Macros, Portions: portions}
	return entry.WithAmount(amount, unit)
}

// WithAmount returns the entry with another amount and unit, counted from the
// same copy. A portion named in another case takes the portion's own spelling.
func (f FoodEntry) WithAmount(amount float64, unit string) FoodEntry {
	f.Amount = amount
	f.Unit = strings.TrimSpace(unit)
	if portion, ok := f.portion(f.Unit); ok && f.Unit != f.Basis {
		f.Unit = portion.Name
	}
	return f
}

func (f FoodEntry) portion(name string) (Portion, bool) {
	for _, portion := range f.Portions {
		if strings.EqualFold(portion.Name, name) {
			return portion, true
		}
	}
	return Portion{}, false
}

// Quantity is the amount in the basis unit, 0 when the unit is unknown.
func (f FoodEntry) Quantity() float64 {
	if f.Unit == f.Basis {
		return f.Amount
	}
	if portion, ok := f.portion(f.Unit); ok {
		return f.Amount * portion.Amount
	}
	return 0
}

// Macros are what the entry adds to its day.
func (f FoodEntry) Macros() Macros {
	scale := f.Quantity() / 100
	return Macros{
		Calories: f.Per100.Calories * scale,
		Protein:  f.Per100.Protein * scale,
		Carbs:    f.Per100.Carbs * scale,
		Fat:      f.Per100.Fat * scale,
	}
}

// Validate reports an amount that isn't above 0 and a unit that is neither
// the basis unit nor one of the copied portions.
func (f FoodEntry) Validate() *diagnostics.Report[string] {
	report := &diagnostics.Report[string]{}
	if !(f.Amount > 0) || math.IsInf(f.Amount, 0) {
		report.Fail("amount", "Enter an amount above 0.")
	}
	if _, ok := f.portion(f.Unit); f.Unit != f.Basis && !ok {
		report.Fail("unit", "Choose "+f.Basis+" or one of the food's portions.")
	}
	return report
}
