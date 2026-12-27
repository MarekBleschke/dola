package app

import (
	"context"
	"errors"
	"slices"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// ErrInvalidGroceryServings says a recipe can't be bought for in this many servings.
var ErrInvalidGroceryServings = errors.New("Use servings above 0 that give amounts Ziva can hold.")

// AddPlan adds what the plan takes to buy as it is now, worked out as for a list
// made from the plan. Repeating a key changes nothing, whatever became of the
// plan or the list since.
func (g *GroceryLists) AddPlan(ctx context.Context, id, planID int64, key string) (GroceryList, error) {
	return g.addCopies(ctx, id, key, func() ([]GroceryEntry, error) {
		view, err := g.plans.View(ctx, planID)
		if err != nil {
			return nil, err
		}
		return groceryPlanEntries(view), nil
	})
}

// AddRecipe adds what cooking servings of the recipe takes to buy, as it is now.
// Its shares name no plan. A key works as for AddPlan.
func (g *GroceryLists) AddRecipe(ctx context.Context, id int64, recipeID domain.RecipeID, servings float64, key string) (GroceryList, error) {
	return g.addCopies(ctx, id, key, func() ([]GroceryEntry, error) {
		if servings <= 0 {
			return nil, ErrInvalidGroceryServings
		}
		items, err := g.recipes.Groceries(ctx, recipeID, servings)
		if err != nil {
			return nil, err
		}
		entries := copiedEntries(items, "")
		if slices.ContainsFunc(entries, func(e GroceryEntry) bool { return !domain.ValidGroceryAmount(e.Amount) }) {
			return nil, ErrInvalidGroceryServings
		}
		return entries, nil
	})
}

// addCopies appends the entries that work returns at the bottom of the list. A
// key already applied to the list leaves it as it is, checks made since
// included, and doesn't run work, whose source may be gone. That differs from
// AddPlanItems, whose repeat brings the checks a device made in the meantime.
func (g *GroceryLists) addCopies(ctx context.Context, id int64, key string, work func() ([]GroceryEntry, error)) (GroceryList, error) {
	saved, err := g.store.GetGroceryList(ctx, id)
	if err != nil {
		return GroceryList{}, err
	}
	if slices.Contains(saved.AppliedKeys, key) {
		return mergeGroceryList(saved), nil
	}
	entries, err := work()
	if err != nil {
		return GroceryList{}, err
	}
	saved, err = g.store.UpdateGroceryListOnce(ctx, id, key, func(l *SavedGroceryList) error {
		appendAtBottom(l, entries)
		g.touch(l)
		return nil
	}, nil)
	return mergeGroceryList(saved), err
}
