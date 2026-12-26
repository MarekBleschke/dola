package domain

import (
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// The codes of the warnings a plan can raise.
const (
	CodePlaceholderMeal diagnostics.Code = "placeholder_meal"
	CodeLeftovers       diagnostics.Code = "leftovers"
	CodeUnitCaseClash   diagnostics.Code = "unit_case_clash"
	CodeUnknownMacros   diagnostics.Code = "unknown_macros"
)

// Warning is something worth knowing about a plan. It never blocks anything.
//
// The domain keeps its dependency on platform/diagnostics for this: every module
// reports problems in the same shape, and collects them by the same rules.
type Warning = diagnostics.Diagnostic[Location]

// CompareNames orders two names A-Z, returning a negative number when a comes
// first. What counts as A-Z depends on the language, so the caller supplies it.
type CompareNames func(a, b string) int

// Assemble builds what a plan yields from the plan and its recipes, warnings
// included. It is a pure function, so every rule can be tested from in-memory
// values. The recipes may come in any order, and recipes the plan doesn't use are
// left out. Names sort by compare.
func Assemble(plan *Plan, recipes []Recipe, compare CompareNames) *PlanView {
	byID := make(map[RecipeID]*Recipe, len(recipes))
	for i := range recipes {
		byID[recipes[i].ID] = &recipes[i]
	}

	resolved := resolveMeals(plan, byID)
	guide := buildGuide(plan.CookOrder, resolved, compare)

	var report diagnostics.Report[Location]
	warnPlaceholders(resolved, &report)
	warnUnknownMacros(resolved, &report)
	warnLeftovers(guide, resolved, &report)

	groceries, clashes := buildGroceryList(resolved, compare)
	for _, clash := range clashes {
		report.Warn(CodeUnitCaseClash, clash.location, clash.message)
	}

	return &PlanView{
		Summary:   buildSummary(plan, resolved),
		Guide:     guide,
		Groceries: groceries,
		Warnings:  report.Warnings(),
	}
}

// warnPlaceholders reports each placeholder, in plan order.
func warnPlaceholders(resolved []resolvedMeal, report *diagnostics.Report[Location]) {
	for _, rm := range resolved {
		if rm.Recipe == nil {
			report.Warn(CodePlaceholderMeal, rm.location(), fmt.Sprintf("placeholder meal %q has no recipe", rm.PlaceholderName))
		}
	}
}

// warnUnknownMacros reports each meal whose recipe has unknown macros, in plan
// order. Like a placeholder, such a meal adds nothing to the totals.
func warnUnknownMacros(resolved []resolvedMeal, report *diagnostics.Report[Location]) {
	for _, rm := range resolved {
		if rm.MacrosUnknown {
			report.Warn(CodeUnknownMacros, rm.location(), fmt.Sprintf("%s has unknown macros, so it adds nothing to the totals", rm.Recipe.Name))
		}
	}
}

// warnLeftovers reports each guide recipe with leftovers, in guide order, at the
// first meal that uses it.
func warnLeftovers(guide PrepGuide, resolved []resolvedMeal, report *diagnostics.Report[Location]) {
	firstMeal := make(map[RecipeID]Location)
	for _, rm := range mealsWithRecipe(resolved) {
		if _, seen := firstMeal[rm.Recipe.ID]; !seen {
			firstMeal[rm.Recipe.ID] = rm.location()
		}
	}

	for _, recipe := range guide.Recipes {
		if recipe.Leftovers {
			report.Warn(CodeLeftovers, firstMeal[recipe.RecipeID], fmt.Sprintf(
				"%s: total servings (%s) is not a multiple of the recipe's servings (%s)",
				recipe.Name, FormatServings(recipe.TotalServings), FormatServings(recipe.ServingCount),
			))
		}
	}
}
