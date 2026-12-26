package domain

// scaledIngredients returns the recipe's ingredients scaled to the servings
// needed.
func scaledIngredients(recipe *Recipe, neededServings float64) []Ingredient {
	scaled := make([]Ingredient, len(recipe.Ingredients))
	for i, ingredient := range recipe.Ingredients {
		scaled[i] = scaleIngredient(ingredient, recipe.Servings, neededServings)
	}
	return scaled
}

// scaleIngredient scales an ingredient's amount by the ratio of needed servings
// to the recipe's serving count. An ingredient from a recipe with zero servings is returned
// unchanged, because there is no ratio to apply.
func scaleIngredient(ingredient Ingredient, servingCount, neededServings float64) Ingredient {
	if servingCount == 0 {
		return ingredient
	}

	scaleFactor := neededServings / servingCount
	return Ingredient{
		Name:   ingredient.Name,
		Amount: ingredient.Amount * scaleFactor,
		Unit:   ingredient.Unit,
	}
}
