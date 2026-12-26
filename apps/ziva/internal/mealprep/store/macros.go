package store

import (
	"database/sql"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// nullMacros is a recipe's macro override as its columns hold it: all four
// values or none, which the schema checks.
type nullMacros struct {
	Calories, Protein, Carbs, Fat sql.NullFloat64
}

func toNullMacros(m *domain.Macros) nullMacros {
	if m == nil {
		return nullMacros{}
	}
	value := func(v float64) sql.NullFloat64 { return sql.NullFloat64{Float64: v, Valid: true} }
	return nullMacros{Calories: value(m.Calories), Protein: value(m.Protein), Carbs: value(m.Carbs), Fat: value(m.Fat)}
}

// macros returns the override, or nil when there is none.
func (n nullMacros) macros() *domain.Macros {
	if !n.Calories.Valid {
		return nil
	}
	return &domain.Macros{Calories: n.Calories.Float64, Protein: n.Protein.Float64, Carbs: n.Carbs.Float64, Fat: n.Fat.Float64}
}
