package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestARecipesMacrosAreItsOverride(t *testing.T) {
	override := domain.Macros{Calories: 420, Protein: 30, Carbs: 50, Fat: 12}
	recipe := withMacros(testRecipe(t, "oats", 2, "100g oats"), override)

	got, known := recipe.Macros()

	if !known || got != override {
		t.Errorf("Macros() = %+v, %v; want %+v, known", got, known, override)
	}
}

// Without an override and with no linked ingredient nothing is counted, so the
// macros are unknown: never a fake zero.
func TestARecipeWithoutAnOverrideHasUnknownMacros(t *testing.T) {
	recipe := withUnknownMacros(testRecipe(t, "oats", 2, "100g oats"))

	got, known := recipe.Macros()

	if known || got != (domain.Macros{}) {
		t.Errorf("Macros() = %+v, %v; want unknown", got, known)
	}
}

// An override of zeros is a real answer, unlike unknown macros.
func TestAnOverrideOfZerosIsKnown(t *testing.T) {
	recipe := withMacros(testRecipe(t, "water", 1, "250ml water"), domain.Macros{})

	if _, known := recipe.Macros(); !known {
		t.Error("Macros() is unknown, want known zeros")
	}
}
