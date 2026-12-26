package domain

// Location says where a warning applies, using ids and indexes into the plan
// document. Parts that don't apply are left unset, and an empty Location means
// the plan as a whole.
type Location struct {
	// RecipeID is the recipe concerned.
	RecipeID Optional[RecipeID]
	// Day is an index into the plan's days.
	Day Optional[int]
	// Meal is an index into the meals of Day.
	Meal Optional[int]
	// Ingredient is an index into the ingredients of the recipe.
	Ingredient Optional[int]
}

// Optional is a value that may be unset, for when zero is a real value: the first
// day is day 0. Unlike a pointer it compares by value, as a location must.
type Optional[T any] struct {
	value T
	set   bool
}

// Some returns an Optional set to value.
func Some[T any](value T) Optional[T] {
	return Optional[T]{value: value, set: true}
}

// Get returns the value and whether it is set.
func (o Optional[T]) Get() (T, bool) {
	return o.value, o.set
}
