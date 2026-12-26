package domain

// GroceryList is the grocery list for a plan: one item per ingredient name and unit.
type GroceryList struct {
	// Items are ordered by ingredient name, then unit.
	Items []GroceryItem
}

// GroceryItem is one line of the grocery list: a single ingredient name,
// totalled over the meals that call for it, in one unit.
type GroceryItem struct {
	// Name is the normalized ingredient name.
	Name string
	// Amount is the total after scaling and merging.
	Amount float64
	// Unit is the base unit of the total, empty when the amount has no unit.
	Unit string
	// Recipes lists each recipe that needs this ingredient and how much of it,
	// A-Z.
	Recipes []RecipeShare
}

// RecipeShare is how much of a grocery item one recipe contributes.
type RecipeShare struct {
	// RecipeID is the recipe.
	RecipeID RecipeID
	// RecipeName is the recipe name.
	RecipeName string
	// Amount is the recipe's share of the total.
	Amount float64
	// Unit is the grocery item's unit.
	Unit string
}
