package app

import (
	"context"
	"errors"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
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
func (d *Days) AddRecentAgain(ctx context.Context, date string, mealType domain.MealTypeID, entryID domain.EntryID) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	source, err := d.entries.EntryByID(ctx, entryID)
	if err != nil {
		return domain.Day{}, err
	}
	again := domain.Entry{Date: day, MealTypeID: mealType, Calorie: source.Calorie, Food: source.Food, Recipe: source.Recipe}
	switch source.Kind() {
	case domain.KindFood:
		copied := *source.Food
		if source.Food.FoodID != 0 {
			food, err := d.foods.Food(ctx, source.Food.FoodID)
			if err != nil && !errors.Is(err, ErrFoodNotFound) {
				return domain.Day{}, err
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
				return domain.Day{}, err
			}
			if err == nil {
				copied = domain.NewRecipeEntry(recipe, copied.Servings)
			}
		}
		again.Recipe = &copied
	}
	report := &diagnostics.Report[string]{}
	if err := d.checkMealType(ctx, mealType, report); err != nil {
		return domain.Day{}, err
	}
	if report.HasErrors() {
		return domain.Day{}, &InvalidEntryError{Problems: report.Errors()}
	}
	if _, err := d.entries.AddEntry(ctx, again); err != nil {
		return domain.Day{}, mealTypeGone(err)
	}
	return d.assemble(ctx, day)
}
