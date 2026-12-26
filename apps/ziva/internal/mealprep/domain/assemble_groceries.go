package domain

// buildGroceryList builds the grocery list from the resolved meals that have a
// recipe, returning the unit-case clashes found while merging.
func buildGroceryList(resolved []resolvedMeal, compare CompareNames) (GroceryList, []unitClash) {
	var meals []mealIngredients

	for _, rm := range mealsWithRecipe(resolved) {
		meals = append(meals, mealIngredients{
			Recipe:      rm.Recipe,
			Location:    rm.location(),
			Ingredients: scaledIngredients(rm.Recipe, rm.Servings),
		})
	}

	items, clashes := mergeIngredients(meals, compare)
	return GroceryList{Items: items}, clashes
}
