package domain

import (
	"fmt"
	"strings"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// CodeUncountedIngredient warns that a linked ingredient's unit is neither its
// food's basis unit nor one of its portions, so it isn't counted.
const CodeUncountedIngredient diagnostics.Code = "uncounted_ingredient"

// ComputedMacros is what a recipe's counted ingredients add up to.
type ComputedMacros struct {
	// Macros are per serving, and zero when nothing is counted.
	Macros Macros
	// Counted is how many ingredients count, of Total.
	Counted int
	Total   int
	// Warnings name each linked ingredient that isn't counted. Locations are
	// paths into the recipe document, such as ingredients[2].
	Warnings []diagnostics.Diagnostic[string]
}

// Known says whether any ingredient is counted. Without one the computed
// macros are unknown, not zero.
func (c ComputedMacros) Known() bool {
	return c.Counted > 0
}

// Computed returns the recipe's computed macros: its counted ingredients added
// up and divided by its serving count. Unlinked ingredients are left out
// quietly; linked ones whose unit doesn't convert are left out with a warning.
func (r Recipe) Computed() ComputedMacros {
	computed := ComputedMacros{Total: len(r.Ingredients)}
	report := &diagnostics.Report[string]{}
	var total Macros
	for i, ingredient := range r.Ingredients {
		if ingredient.Food == nil {
			continue
		}
		macros, problem := ingredient.counted()
		if problem != "" {
			report.Warn(CodeUncountedIngredient, fmt.Sprintf("ingredients[%d]", i), problem)
			continue
		}
		total = total.add(macros)
		computed.Counted++
	}
	computed.Warnings = report.Warnings()
	if computed.Known() && r.Servings > 0 {
		computed.Macros = total.divide(r.Servings)
	} else {
		computed.Counted = 0
	}
	return computed
}

// counted returns the macros a linked ingredient adds, or why it can't count.
// Its amount converts kg to g and L to ml, and then must be in its food's basis
// unit or a number of one of its portions. There is no g↔ml conversion.
func (i Ingredient) counted() (Macros, string) {
	food := *i.Food
	amount, unit := toBaseUnit(i.Amount, i.Unit)
	if unit == string(food.Basis) {
		return food.Macros.Scale(amount / 100), ""
	}
	for _, portion := range food.Portions {
		if i.Unit != "" && strings.EqualFold(portion.Name, i.Unit) {
			return food.Macros.Scale(i.Amount * portion.Amount / 100), ""
		}
	}
	if i.Unit == "" {
		return Macros{}, fmt.Sprintf("Give a unit of %s or a portion of %s to count this ingredient.", food.Basis, food.Name)
	}
	return Macros{}, fmt.Sprintf("%s is per 100 %s and has no portion called %s, so this ingredient isn't counted.", food.Name, food.Basis, i.Unit)
}
