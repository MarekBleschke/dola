package domain

// Plan is a sequence of days holding meals. It carries no dates, and nothing
// bounds it to seven days.
type Plan struct {
	// Name is the plan name.
	Name string

	// Days is the ordered list of days. Labels can repeat.
	Days []Day

	// CookOrder is the sequence of the plan's recipes in its prep guide.
	// Recipes left out of it come after, A-Z.
	CookOrder []RecipeID
}

// Day is one day of a plan.
type Day struct {
	// ID names the day, whatever its label and place.
	ID int64

	// Label is the free-text label of the day.
	Label string

	// Meals is the ordered list of meals for this day.
	Meals []Meal
}

// Meal is an entry in a day of a plan: a recipe, or a placeholder when RecipeID
// is nil.
type Meal struct {
	// ID names the meal, whatever its place and content.
	ID int64

	// MealType is the slot the meal takes in the day.
	MealType string

	// RecipeID is the recipe the meal uses, nil for a placeholder.
	RecipeID *RecipeID

	// PlaceholderName is the name a placeholder has in place of a recipe.
	PlaceholderName string

	// Servings is the number of servings to prepare. Fractions are allowed.
	Servings float64
}
