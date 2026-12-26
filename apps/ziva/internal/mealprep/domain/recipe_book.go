package domain

// RecipeBookID identifies a recipe book. A book keeps it when renamed.
type RecipeBookID int64

// RecipeBook is a named collection of recipes and variant groups, put together
// by hand. It exists on its own, empty included, and has nothing to do with
// recipe tags. Its name is unique ignoring case.
type RecipeBook struct {
	ID   RecipeBookID
	Name string
}
