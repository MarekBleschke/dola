package app

import (
	"context"
	"errors"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// Recent returns what was recently used in mealType: the latest entry of each
// food, recipe or calorie entry name, newest first. Each is the entry as it
// was added, with its amount or servings.
func (d *Days) Recent(ctx context.Context, mealType domain.MealTypeID) ([]domain.Entry, error) {
	entries, err := d.entries.LatestEntries(ctx, mealType)
	if err != nil {
		return nil, err
	}
	return domain.Recent(entries), nil
}

// AddRecentAgain adds the entry with entryID again, on date in mealType, with
// the same amount or servings. A food or recipe is copied again from its
// current state; one that was deleted, or a food that no longer has the
// entry's unit, is added from the entry's own copied values. A calorie entry
// is copied as it is.
func (d *Days) AddRecentAgain(ctx context.Context, key requestkeys.Key, date string, mealType domain.MealTypeID, entryID domain.EntryID) (domain.Day, error) {
	asked := struct {
		MealType domain.MealTypeID
		Entry    domain.EntryID
	}{mealType, entryID}
	return d.addOnce(ctx, key, "add-intake-recent-entry", date, asked, func(ctx context.Context, day domain.Date) ([]domain.Entry, error) {
		again, err := d.freshCopy(ctx, entryID)
		if err != nil {
			return nil, err
		}
		report := &diagnostics.Report[string]{}
		if err := d.checkMealType(ctx, mealType, report); err != nil {
			return nil, err
		}
		if report.HasErrors() {
			return nil, &InvalidEntryError{Problems: report.Errors()}
		}
		again.Date, again.MealTypeID = day, mealType
		return d.addOne(ctx, again)
	})
}

// freshCopy returns a new entry of what the entry with id was made from, as
// AddRecentAgain describes, on no date yet.
func (d *Days) freshCopy(ctx context.Context, id domain.EntryID) (domain.Entry, error) {
	source, err := d.entries.EntryByID(ctx, id)
	if err != nil {
		return domain.Entry{}, err
	}
	again := domain.Entry{Calorie: source.Calorie, Food: source.Food, Recipe: source.Recipe}
	switch source.Kind() {
	case domain.KindFood:
		copied := *source.Food
		if source.Food.FoodID != 0 {
			food, err := d.foods.Food(ctx, source.Food.FoodID)
			if err != nil && !errors.Is(err, ErrFoodNotFound) {
				return domain.Entry{}, err
			}
			if fresh := domain.NewFoodEntry(food, copied.Amount, copied.Unit); err == nil && !fresh.Validate().HasErrors() {
				copied = fresh
			}
		}
		again.Food = &copied
	case domain.KindRecipe:
		copied := *source.Recipe
		if source.Recipe.RecipeID != 0 {
			recipe, err := d.recipes.Recipe(ctx, source.Recipe.RecipeID)
			if err != nil && !errors.Is(err, ErrRecipeNotFound) {
				return domain.Entry{}, err
			}
			if err == nil {
				copied = domain.NewRecipeEntry(recipe, copied.Servings)
			}
		}
		again.Recipe = &copied
	}
	return again, nil
}
