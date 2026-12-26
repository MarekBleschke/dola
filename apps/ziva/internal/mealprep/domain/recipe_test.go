package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestMacrosScale(t *testing.T) {
	perServing := domain.Macros{Protein: 10, Carbs: 20, Fat: 4, Calories: 200}

	tests := []struct {
		name     string
		servings float64
		want     domain.Macros
	}{
		{name: "one serving is unchanged", servings: 1, want: perServing},
		{name: "whole servings", servings: 2, want: domain.Macros{Protein: 20, Carbs: 40, Fat: 8, Calories: 400}},
		{name: "fractional servings", servings: 1.5, want: domain.Macros{Protein: 15, Carbs: 30, Fat: 6, Calories: 300}},
		{name: "less than one serving", servings: 0.5, want: domain.Macros{Protein: 5, Carbs: 10, Fat: 2, Calories: 100}},
		{name: "zero servings is zero macros", servings: 0, want: domain.Macros{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := perServing.Scale(tt.servings); got != tt.want {
				t.Errorf("Scale(%v) = %+v, want %+v", tt.servings, got, tt.want)
			}
		})
	}
}
