package domain

// Groceries returns what cooking servings of the recipe takes to buy: its
// ingredients scaled and merged into grocery items as a plan's are, sorted by
// name.
func (r *Recipe) Groceries(servings float64, compare CompareNames) GroceryList {
	items, _ := mergeIngredients([]mealIngredients{{Recipe: r, Ingredients: scaledIngredients(r, servings)}}, compare)
	return GroceryList{Items: items}
}
