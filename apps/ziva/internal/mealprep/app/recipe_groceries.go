package app

import (
	"context"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// RecipeGroceries is a recipe with the grocery items one whole recipe takes.
type RecipeGroceries struct {
	ID       domain.RecipeID
	Name     string
	Servings float64
	Tags     []string
	Items    []domain.GroceryItem
}

// AllGroceries returns every recipe's groceries, sorted by recipe name. A device
// keeps them to add recipes to grocery lists without the server.
func (r *Recipes) AllGroceries(ctx context.Context) ([]RecipeGroceries, error) {
	summaries, err := r.List(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]RecipeGroceries, 0, len(summaries))
	for _, s := range summaries {
		recipe := domain.Recipe{ID: s.ID, Name: s.Name, Servings: s.Servings, Ingredients: s.Ingredients}
		all = append(all, RecipeGroceries{ID: s.ID, Name: s.Name, Servings: s.Servings, Tags: s.Tags, Items: recipe.Groceries(s.Servings, r.compare).Items})
	}
	return all, nil
}

// Groceries returns what cooking servings of one recipe takes to buy.
func (r *Recipes) Groceries(ctx context.Context, id domain.RecipeID, servings float64) ([]domain.GroceryItem, error) {
	document, err := r.store.Recipe(ctx, id)
	if err != nil {
		return nil, err
	}
	return document.Recipe.Groceries(servings, r.compare).Items, nil
}
