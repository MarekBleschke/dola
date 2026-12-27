package domain

// PlanView is what a plan yields: its summary, its prep guide, its grocery list
// and its warnings.
type PlanView struct {
	Summary   Summary
	Guide     PrepGuide
	Groceries GroceryList
	// Warnings come in a fixed order: placeholders, unknown macros, leftovers,
	// unit-case clashes.
	Warnings []Warning
}

// Summary is the plan day by day, with its macros.
type Summary struct {
	// Days holds one entry per day of the plan, in plan order.
	Days []DaySummary

	// AveragePerDay is the plan's macros averaged over all its days.
	AveragePerDay Macros
}

// DaySummary holds the meals and macros of one day of the plan.
type DaySummary struct {
	// ID is the plan day's ID.
	ID int64

	// Label is the day's label.
	Label string

	// Meals are the day's meals, in plan order.
	Meals []MealSummary

	// Macros are the day's totals.
	Macros Macros
}

// MealSummary is one meal of a day: what it is, how much, and its macros.
type MealSummary struct {
	// ID is the meal's ID in the plan.
	ID int64

	// MealType is the slot the meal takes in the day.
	MealType string

	// RecipeID is the meal's recipe, nil for a placeholder.
	RecipeID *RecipeID

	// Name is the recipe name, or the placeholder's name.
	Name string

	// Servings for this meal.
	Servings float64

	// Macros for this meal, scaled to servings. Zero for a placeholder, and
	// for a recipe with unknown macros.
	Macros Macros

	// MacrosUnknown says the meal's recipe has unknown macros.
	MacrosUnknown bool
}

// PrepGuide is the plan as seen while cooking.
type PrepGuide struct {
	// Recipes are the plan's recipes in cook order, then A-Z.
	Recipes []GuideRecipe
}

// GuideRecipe is one whole recipe of the prep guide.
type GuideRecipe struct {
	// RecipeID is the recipe this row stands for.
	RecipeID RecipeID

	// Name is the recipe name.
	Name string

	// Placed says the plan's cook order names this recipe.
	Placed bool

	// TotalServings is how much of the recipe the plan makes.
	TotalServings float64

	// ServingCount is the recipe's own serving count, which the API serves as
	// recipeServings.
	ServingCount float64

	// Leftovers says the total servings don't divide evenly by the recipe's
	// serving count.
	Leftovers bool

	// Ingredients are the recipe's ingredients scaled to TotalServings.
	Ingredients []Ingredient

	// Description is the recipe's description.
	Description string
}
