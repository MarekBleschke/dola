package domain

import (
	"cmp"
	"math"
	"slices"
)

// servingsTolerance is far below any fraction of a serving someone would plan
// and far above the error of adding up a plan's servings and dividing them by a
// recipe's serving count.
const servingsTolerance = 1e-9

// buildGuide lists the recipes the resolved meals use: those named in the cook
// order first, in that order, then the rest A-Z. Placeholders add nothing, and
// cook order entries the plan has no meal for are ignored.
func buildGuide(cookOrder []RecipeID, resolved []resolvedMeal, compare CompareNames) PrepGuide {
	used := make(map[RecipeID]*Recipe)
	totals := make(map[RecipeID]float64)
	for _, rm := range mealsWithRecipe(resolved) {
		used[rm.Recipe.ID] = rm.Recipe
		totals[rm.Recipe.ID] += rm.Servings
	}

	var guide PrepGuide
	for _, id := range cookOrder {
		if recipe, ok := used[id]; ok {
			guide.Recipes = append(guide.Recipes, guideRecipe(recipe, totals[id], true))
			delete(used, id)
		}
	}

	var unplaced []GuideRecipe
	for id, recipe := range used {
		unplaced = append(unplaced, guideRecipe(recipe, totals[id], false))
	}
	slices.SortFunc(unplaced, func(a, b GuideRecipe) int {
		return compareRecipes(compare, recipeKey{a.Name, a.RecipeID}, recipeKey{b.Name, b.RecipeID})
	})
	guide.Recipes = append(guide.Recipes, unplaced...)

	return guide
}

// guideRecipe builds the guide row for a recipe and its total servings.
func guideRecipe(recipe *Recipe, totalServings float64, placed bool) GuideRecipe {
	return GuideRecipe{
		RecipeID:      recipe.ID,
		Name:          recipe.Name,
		Placed:        placed,
		TotalServings: totalServings,
		ServingCount:  recipe.Servings,
		Leftovers:     leavesLeftovers(totalServings, recipe.Servings),
		Ingredients:   scaledIngredients(recipe, totalServings),
		Description:   recipe.Description,
	}
}

// leavesLeftovers says the total doesn't divide evenly by the serving count.
// Both can be fractions, so a difference within servingsTolerance is rounding error.
func leavesLeftovers(totalServings, servingCount float64) bool {
	if servingCount <= 0 {
		return false
	}
	multiple := totalServings / servingCount
	return math.Abs(multiple-math.Round(multiple)) > servingsTolerance
}

// recipeKey is what recipes are sorted by.
type recipeKey struct {
	name string
	id   RecipeID
}

// compareRecipes orders recipes A-Z, falling back on the id because two recipes
// may share a name.
func compareRecipes(compare CompareNames, a, b recipeKey) int {
	return cmp.Or(compare(a.name, b.name), cmp.Compare(a.id, b.id))
}
