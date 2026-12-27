package domain

// buildSummary creates one DaySummary per day of the plan, even when labels
// repeat or a day holds no meals. The average counts every day, and a
// placeholder's macros are zero, and so are those of a recipe with unknown
// macros.
func buildSummary(plan *Plan, resolved []resolvedMeal) Summary {
	days := make([]DaySummary, len(plan.Days))
	for i, day := range plan.Days {
		days[i].ID = day.ID
		days[i].Label = day.Label
	}

	var total Macros
	for _, rm := range resolved {
		day := &days[rm.DayIndex]
		day.Meals = append(day.Meals, rm.summary())
		day.Macros = day.Macros.add(rm.Macros)
		total = total.add(rm.Macros)
	}

	summary := Summary{Days: days}
	if len(days) > 0 {
		summary.AveragePerDay = total.divide(float64(len(days)))
	}
	return summary
}

// summary is the meal as the plan's summary shows it.
func (rm resolvedMeal) summary() MealSummary {
	meal := MealSummary{
		ID:            rm.MealID,
		MealType:      rm.MealType,
		Name:          rm.PlaceholderName,
		Servings:      rm.Servings,
		Macros:        rm.Macros,
		MacrosUnknown: rm.MacrosUnknown,
	}
	if rm.Recipe != nil {
		id := rm.Recipe.ID
		meal.RecipeID = &id
		meal.Name = rm.Recipe.Name
	}
	return meal
}
