package domain

// resolvedMeal is one meal of the plan with every plan rule already applied.
// Every section is built from these, never from Meal values.
type resolvedMeal struct {
	// DayIndex is the position of the meal's day in the plan: labels repeat.
	DayIndex int
	// MealIndex is the position of the meal in its day.
	MealIndex int
	// MealID is the meal's ID.
	MealID   int64
	MealType string
	// Recipe is nil for a placeholder.
	Recipe *Recipe
	// PlaceholderName is the placeholder's name.
	PlaceholderName string
	Servings        float64
	// Macros is the recipe's macros scaled to Servings; zero for a placeholder
	// or a recipe with unknown macros.
	Macros Macros
	// MacrosUnknown says the meal's recipe has unknown macros.
	MacrosUnknown bool
}

// location is where the meal sits in the plan, with its recipe if it has one.
func (rm resolvedMeal) location() Location {
	location := Location{Day: Some(rm.DayIndex), Meal: Some(rm.MealIndex)}
	if rm.Recipe != nil {
		location.RecipeID = Some(rm.Recipe.ID)
	}
	return location
}

// mealsWithRecipe leaves out the placeholders, keeping the order.
func mealsWithRecipe(resolved []resolvedMeal) []resolvedMeal {
	var meals []resolvedMeal
	for _, rm := range resolved {
		if rm.Recipe != nil {
			meals = append(meals, rm)
		}
	}
	return meals
}

// resolveMeals applies every plan rule to every meal, in plan order and, within
// a day, in the order the plan holds them. A meal whose recipe isn't among
// recipes resolves as a placeholder.
func resolveMeals(plan *Plan, recipes map[RecipeID]*Recipe) []resolvedMeal {
	var resolved []resolvedMeal

	for dayIndex, day := range plan.Days {
		for mealIndex, planned := range day.Meals {
			rm := resolvedMeal{
				DayIndex:        dayIndex,
				MealIndex:       mealIndex,
				MealID:          planned.ID,
				MealType:        planned.MealType,
				PlaceholderName: planned.PlaceholderName,
				Servings:        planned.Servings,
			}
			if planned.RecipeID != nil {
				rm.Recipe = recipes[*planned.RecipeID]
			}
			if rm.Recipe != nil {
				macros, known := rm.Recipe.Macros()
				rm.Macros = macros.Scale(rm.Servings)
				rm.MacrosUnknown = !known
			}
			resolved = append(resolved, rm)
		}
	}

	return resolved
}
