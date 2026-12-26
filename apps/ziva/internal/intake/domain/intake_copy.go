package domain

// CopyTo returns a new entry on date in mealType holding exactly the values e
// holds, plan name included. Nothing is read again from its food or recipe.
func (e Entry) CopyTo(date Date, mealType MealTypeID) Entry {
	e.ID, e.Date, e.MealTypeID = 0, date, mealType
	return e
}
