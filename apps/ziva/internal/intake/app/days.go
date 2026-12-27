// Package app holds intake's use cases: load, call the domain, return results.
// It defines its own ports, including the read port for ziva's shared meal
// types, so that it never depends on meal prep's code.
package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

var (
	// ErrInvalidDate says a date isn't a calendar date written as YYYY-MM-DD.
	ErrInvalidDate = errors.New("a date must be written as YYYY-MM-DD")
	// ErrEntryNotFound says no entry has that id on that date.
	ErrEntryNotFound = errors.New("no such intake entry on that date")
	// ErrMealTypeNotFound says no meal type has that id. Stores return it when a
	// meal type went away after the use case checked it.
	ErrMealTypeNotFound = errors.New("no such meal type")
	// ErrFoodNotFound says no food has that id.
	ErrFoodNotFound = errors.New("no such food")
	// ErrRecipeNotFound says no recipe has that id.
	ErrRecipeNotFound = errors.New("no such recipe")
)

// InvalidEntryError rejects an entry, listing every problem in it. Locations
// are the submitted fields, such as calories or mealTypeId.
type InvalidEntryError struct {
	Problems []diagnostics.Diagnostic[string]
}

func (e *InvalidEntryError) Error() string {
	return fmt.Sprintf("invalid intake entry: %d problems", len(e.Problems))
}

// MealTypeReader reads ziva's shared meal types, which intake groups by.
type MealTypeReader interface {
	// ListMealTypes returns every meal type in list order, never nil.
	ListMealTypes(ctx context.Context) ([]domain.MealType, error)
}

// FoodReader reads the user's foods, which food entries are copied from.
type FoodReader interface {
	// Food returns the food with id, or ErrFoodNotFound.
	Food(ctx context.Context, id domain.FoodID) (domain.Food, error)
}

// FoundRecipe is a recipe a recipe search found, with what a picker groups it
// by. Only the recipe is ever copied into an entry.
type FoundRecipe struct {
	domain.Recipe
	// VariantGroup is the recipe's variant group, nil when it stands alone.
	VariantGroup *VariantGroup
	// OwnName says the recipe's own name matched the query, not only its
	// group's name. A blank query matches no recipe by its name.
	OwnName bool
}

// VariantGroup is a set of recipes that are versions of one dish, as meal
// prep groups them. Intake only shows it while searching and stores nothing
// about it.
type VariantGroup struct {
	ID   int64
	Name string
}

// RecipeReader reads the user's recipes, which recipe entries are copied
// from, with their effective macros per serving.
type RecipeReader interface {
	// FindRecipes returns the recipes whose own names or variant groups'
	// names match query, in name order, never nil. Every word of query starts a
	// word of the name, ignoring case and diacritics, as food search does; an
	// empty query matches every recipe.
	FindRecipes(ctx context.Context, query string) ([]FoundRecipe, error)
	// Recipe returns the recipe with id, or ErrRecipeNotFound.
	Recipe(ctx context.Context, id domain.RecipeID) (domain.Recipe, error)
}

// EntryStore is the storage port for intake entries. An entry is always named
// by its date as well as its id, so that it can't be reached, or moved, from
// another date.
type EntryStore interface {
	// EntriesOn returns a date's entries in the order they were added, never nil.
	EntriesOn(ctx context.Context, date domain.Date) ([]domain.Entry, error)
	// EntriesBetween returns the entries of every date from from to to, both
	// included, in the order they were added, never nil.
	EntriesBetween(ctx context.Context, from, to domain.Date) ([]domain.Entry, error)
	// AddEntries stores new entries under new ids in order, all or none, and
	// returns them with their ids. It returns ErrMealTypeNotFound if the storage
	// refuses a meal type.
	AddEntries(ctx context.Context, entries []domain.Entry) ([]domain.Entry, error)
	// Entry returns the entry with id on date, or ErrEntryNotFound.
	Entry(ctx context.Context, date domain.Date, id domain.EntryID) (domain.Entry, error)
	// LatestEntries returns the latest entries of a meal type on any date, newest
	// first, never nil. It reads a bounded number of them.
	LatestEntries(ctx context.Context, mealType domain.MealTypeID) ([]domain.Entry, error)
	// EntryByID returns the entry with id on whatever date, or ErrEntryNotFound.
	EntryByID(ctx context.Context, id domain.EntryID) (domain.Entry, error)
	// UpdateCalorieEntry replaces what was typed for the calorie entry with id
	// on date. It returns ErrEntryNotFound, also for an entry of another kind.
	UpdateCalorieEntry(ctx context.Context, date domain.Date, id domain.EntryID, entry domain.CalorieEntry) error
	// UpdateFoodAmount sets the amount and unit of the food entry with id on
	// date. It returns ErrEntryNotFound, also for an entry of another kind.
	UpdateFoodAmount(ctx context.Context, date domain.Date, id domain.EntryID, amount float64, unit string) error
	// UpdateRecipeServings sets the servings of the recipe entry with id on
	// date. It returns ErrEntryNotFound, also for an entry of another kind.
	UpdateRecipeServings(ctx context.Context, date domain.Date, id domain.EntryID, servings float64) error
	// ReplaceRecipeEntry turns the recipe entry with id on date into the
	// calorie entry typed for it, in the same place. It returns
	// ErrEntryNotFound, also for an entry of another kind.
	ReplaceRecipeEntry(ctx context.Context, date domain.Date, id domain.EntryID, entry domain.CalorieEntry) error
	// MoveEntry gives the entry with id on date another meal type. It returns
	// ErrEntryNotFound or ErrMealTypeNotFound.
	MoveEntry(ctx context.Context, date domain.Date, id domain.EntryID, mealType domain.MealTypeID) error
	// RemoveEntry deletes the entry with id on date, or returns ErrEntryNotFound.
	RemoveEntry(ctx context.Context, date domain.Date, id domain.EntryID) error
	// ClearDay deletes every entry on date, in one step; a day with none is
	// left as it is.
	ClearDay(ctx context.Context, date domain.Date) error
}

// Days holds the use cases for intake days. Every change returns the whole
// day as it now stands. One that adds entries takes a request key: repeated
// under the same key, it adds nothing.
type Days struct {
	mealTypes MealTypeReader
	entries   EntryStore
	goals     GoalStore
	foods     FoodReader
	resolver  FoodResolver
	recipes   RecipeReader
	keys      *requestkeys.Keys
}

// NewDays returns the intake-day use cases. resolver creates the Foods that
// new food entries name by Catalog key or describe. Adds are remembered in keys.
func NewDays(mealTypes MealTypeReader, entries EntryStore, goals GoalStore, foods FoodReader, resolver FoodResolver, recipes RecipeReader, keys *requestkeys.Keys) *Days {
	return &Days{mealTypes: mealTypes, entries: entries, goals: goals, foods: foods, resolver: resolver, recipes: recipes, keys: keys}
}

// FindRecipes returns the recipes whose own or variant groups' names match
// query, to add as recipe entries.
func (d *Days) FindRecipes(ctx context.Context, query string) ([]FoundRecipe, error) {
	return d.recipes.FindRecipes(ctx, query)
}

// AddRecipeEntry copies the recipe with recipeID, its name and its macros per
// serving as they are now, into a new entry of servings on date in mealType.
// A recipe with unknown macros is added too: it counts nothing and warns.
func (d *Days) AddRecipeEntry(ctx context.Context, key requestkeys.Key, date string, mealType domain.MealTypeID, recipeID domain.RecipeID, servings float64) (domain.Day, error) {
	asked := struct {
		MealType domain.MealTypeID
		Recipe   domain.RecipeID
		Servings *float64
	}{mealType, recipeID, sentNumber(servings)}
	return d.addOnce(ctx, key, "add-intake-recipe-entry", date, asked, func(ctx context.Context, day domain.Date) ([]domain.Entry, error) {
		recipe, err := d.recipes.Recipe(ctx, recipeID)
		if err != nil && !errors.Is(err, ErrRecipeNotFound) {
			return nil, err
		}
		entry := domain.NewRecipeEntry(recipe, servings)
		report := entry.Validate()
		if err != nil {
			report.Fail("recipeId", "Choose a recipe.")
		}
		if err := d.checkMealType(ctx, mealType, report); err != nil {
			return nil, err
		}
		if report.HasErrors() {
			return nil, &InvalidEntryError{Problems: report.Errors()}
		}
		return d.addOne(ctx, domain.Entry{Date: day, MealTypeID: mealType, Recipe: &entry})
	})
}

// ChangeRecipeServings gives the recipe entry with id on date other servings,
// counted from the macros copied into the entry.
func (d *Days) ChangeRecipeServings(ctx context.Context, date string, id domain.EntryID, servings float64) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	entry, err := d.entries.Entry(ctx, day, id)
	if err != nil {
		return domain.Day{}, err
	}
	if entry.Kind() != domain.KindRecipe {
		return domain.Day{}, ErrEntryNotFound
	}
	changed := entry.Recipe.WithServings(servings)
	if report := changed.Validate(); report.HasErrors() {
		return domain.Day{}, &InvalidEntryError{Problems: report.Errors()}
	}
	if err := d.entries.UpdateRecipeServings(ctx, day, id, changed.Servings); err != nil {
		return domain.Day{}, err
	}
	return d.assemble(ctx, day)
}

// TypeRecipeEntryByHand turns the recipe entry with id on date, whose macros
// are unknown, into the calorie entry typed for it. Entries of another kind,
// and recipe entries whose macros are known, are not found.
func (d *Days) TypeRecipeEntryByHand(ctx context.Context, date string, id domain.EntryID, draft domain.CalorieEntry) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	entry, err := d.entries.Entry(ctx, day, id)
	if err != nil {
		return domain.Day{}, err
	}
	typed := draft.Tidied()
	if _, ok := entry.TypedByHand(typed); !ok {
		return domain.Day{}, ErrEntryNotFound
	}
	if report := typed.Validate(); report.HasErrors() {
		return domain.Day{}, &InvalidEntryError{Problems: report.Errors()}
	}
	if err := d.entries.ReplaceRecipeEntry(ctx, day, id, typed); err != nil {
		return domain.Day{}, err
	}
	return d.assemble(ctx, day)
}

// Day returns the intake day of date, which may hold nothing yet.
func (d *Days) Day(ctx context.Context, date string) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	return d.assemble(ctx, day)
}

// AddCalorieEntry checks a calorie entry and puts it on date in mealType.
func (d *Days) AddCalorieEntry(ctx context.Context, key requestkeys.Key, date string, mealType domain.MealTypeID, draft domain.CalorieEntry) (domain.Day, error) {
	asked := struct {
		MealType domain.MealTypeID
		Entry    domain.CalorieEntry
	}{mealType, draft}
	return d.addOnce(ctx, key, "add-intake-entry", date, asked, func(ctx context.Context, day domain.Date) ([]domain.Entry, error) {
		entry := draft.Tidied()
		report := entry.Validate()
		if err := d.checkMealType(ctx, mealType, report); err != nil {
			return nil, err
		}
		if report.HasErrors() {
			return nil, &InvalidEntryError{Problems: report.Errors()}
		}
		return d.addOne(ctx, domain.Entry{Date: day, MealTypeID: mealType, Calorie: entry})
	})
}

// UpdateCalorieEntry checks a calorie entry and replaces what was typed for
// the entry with id on date. Its meal type stays.
func (d *Days) UpdateCalorieEntry(ctx context.Context, date string, id domain.EntryID, draft domain.CalorieEntry) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	entry := draft.Tidied()
	if report := entry.Validate(); report.HasErrors() {
		return domain.Day{}, &InvalidEntryError{Problems: report.Errors()}
	}
	if err := d.entries.UpdateCalorieEntry(ctx, day, id, entry); err != nil {
		return domain.Day{}, err
	}
	return d.assemble(ctx, day)
}

// AddFoodEntry copies the Food ref names into a new entry of amount in unit,
// on date in mealType. The unit is the Food's basis unit or one of its
// portions. A Catalog product or a new Food becomes a Food only when the entry
// is saved, together with it: a refused entry leaves no Food behind.
func (d *Days) AddFoodEntry(ctx context.Context, key requestkeys.Key, date string, mealType domain.MealTypeID, ref FoodReference, amount float64, unit string) (domain.Day, error) {
	asked := struct {
		MealType domain.MealTypeID
		Food     FoodReference
		Amount   *float64
		Unit     string
	}{mealType, ref, sentNumber(amount), unit}
	return d.addOnce(ctx, key, "add-intake-food-entry", date, asked, func(ctx context.Context, day domain.Date) ([]domain.Entry, error) {
		return d.addReferredFood(ctx, day, mealType, ref, amount, unit)
	})
}

// addReferredFood adds an entry of the Food ref names, creating the Food first
// where ref asks for it.
func (d *Days) addReferredFood(ctx context.Context, day domain.Date, mealType domain.MealTypeID, ref FoodReference, amount float64, unit string) (added []domain.Entry, err error) {
	if named := ref.named(); named != 1 {
		report := &diagnostics.Report[string]{}
		if named == 0 {
			report.Fail("foodId", "Choose a food.")
		} else {
			report.Fail("foodId", "Choose one food: a food id, a Catalog key or a new food.")
		}
		return nil, d.refused(ctx, mealType, report)
	}
	add := func(ctx context.Context, food domain.Food) (err error) {
		added, err = d.addFoodEntry(ctx, day, mealType, food, amount, unit)
		return err
	}
	if ref.ID != 0 {
		var food domain.Food
		if food, err = d.foods.Food(ctx, ref.ID); err == nil {
			err = add(ctx, food)
		}
	} else {
		err = d.resolver.WithFood(ctx, ref, add)
	}
	if report, aboutFood := foodProblems(err); aboutFood {
		return nil, d.refused(ctx, mealType, report)
	}
	if err != nil {
		return nil, err
	}
	return added, nil
}

// refused refuses an entry for the problems with its Food, and with its meal
// type, which is checked without the Food.
func (d *Days) refused(ctx context.Context, mealType domain.MealTypeID, report *diagnostics.Report[string]) error {
	if err := d.checkMealType(ctx, mealType, report); err != nil {
		return err
	}
	return &InvalidEntryError{Problems: report.Errors()}
}

// addFoodEntry copies food into a new entry, or refuses the entry.
func (d *Days) addFoodEntry(ctx context.Context, day domain.Date, mealType domain.MealTypeID, food domain.Food, amount float64, unit string) ([]domain.Entry, error) {
	entry := domain.NewFoodEntry(food, amount, unit)
	report := entry.Validate()
	if err := d.checkMealType(ctx, mealType, report); err != nil {
		return nil, err
	}
	if report.HasErrors() {
		return nil, &InvalidEntryError{Problems: report.Errors()}
	}
	return d.addOne(ctx, domain.Entry{Date: day, MealTypeID: mealType, Food: &entry})
}

// ChangeFoodAmount gives the food entry with id on date another amount and
// unit, counted from the food as copied into the entry.
func (d *Days) ChangeFoodAmount(ctx context.Context, date string, id domain.EntryID, amount float64, unit string) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	entry, err := d.entries.Entry(ctx, day, id)
	if err != nil {
		return domain.Day{}, err
	}
	if entry.Kind() != domain.KindFood {
		return domain.Day{}, ErrEntryNotFound
	}
	changed := entry.Food.WithAmount(amount, unit)
	if report := changed.Validate(); report.HasErrors() {
		return domain.Day{}, &InvalidEntryError{Problems: report.Errors()}
	}
	if err := d.entries.UpdateFoodAmount(ctx, day, id, changed.Amount, changed.Unit); err != nil {
		return domain.Day{}, err
	}
	return d.assemble(ctx, day)
}

// MoveEntry puts the entry with id on date into another meal type of the same
// date.
func (d *Days) MoveEntry(ctx context.Context, date string, id domain.EntryID, mealType domain.MealTypeID) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	report := &diagnostics.Report[string]{}
	if err := d.checkMealType(ctx, mealType, report); err != nil {
		return domain.Day{}, err
	}
	if report.HasErrors() {
		return domain.Day{}, &InvalidEntryError{Problems: report.Errors()}
	}
	if err := d.entries.MoveEntry(ctx, day, id, mealType); err != nil {
		return domain.Day{}, mealTypeGone(err)
	}
	return d.assemble(ctx, day)
}

// RemoveEntry deletes the entry with id on date.
func (d *Days) RemoveEntry(ctx context.Context, date string, id domain.EntryID) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	if err := d.entries.RemoveEntry(ctx, day, id); err != nil {
		return domain.Day{}, err
	}
	return d.assemble(ctx, day)
}

// ClearDay removes every entry on date, in every meal type. The daily goal and
// other dates stay as they are.
func (d *Days) ClearDay(ctx context.Context, date string) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	if err := d.entries.ClearDay(ctx, day); err != nil {
		return domain.Day{}, err
	}
	return d.assemble(ctx, day)
}

// SetOneDayGoal checks a goal and makes it the one of date alone, used instead
// of the regular goal.
func (d *Days) SetOneDayGoal(ctx context.Context, date string, goal domain.Macros) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	if report := goal.ValidateGoal(); report.HasErrors() {
		return domain.Day{}, &InvalidGoalError{Problems: report.Errors()}
	}
	if err := d.goals.SetOneDayGoal(ctx, day, goal); err != nil {
		return domain.Day{}, err
	}
	return d.assemble(ctx, day)
}

// RemoveOneDayGoal returns date to the regular goal.
func (d *Days) RemoveOneDayGoal(ctx context.Context, date string) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	if err := d.goals.RemoveOneDayGoal(ctx, day); err != nil {
		return domain.Day{}, err
	}
	return d.assemble(ctx, day)
}

func (d *Days) assemble(ctx context.Context, date domain.Date) (domain.Day, error) {
	mealTypes, err := d.mealTypes.ListMealTypes(ctx)
	if err != nil {
		return domain.Day{}, err
	}
	entries, err := d.entries.EntriesOn(ctx, date)
	if err != nil {
		return domain.Day{}, err
	}
	versions, err := d.goals.ListGoals(ctx)
	if err != nil {
		return domain.Day{}, err
	}
	oneDay, err := d.goals.OneDayGoal(ctx, date)
	if err != nil {
		return domain.Day{}, err
	}
	tolerances, err := currentTolerances(ctx, d.goals)
	if err != nil {
		return domain.Day{}, err
	}
	return domain.AssembleDay(date, mealTypes, entries).WithGoal(versions, oneDay, tolerances), nil
}

// checkMealType reports a meal type that isn't on the list.
func (d *Days) checkMealType(ctx context.Context, id domain.MealTypeID, report *diagnostics.Report[string]) error {
	mealTypes, err := d.mealTypes.ListMealTypes(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(mealTypes, func(mealType domain.MealType) bool { return mealType.ID == id }) {
		report.Fail("mealTypeId", "Choose a meal type.")
	}
	return nil
}

// mealTypeGone reports a meal type deleted after the check like any other
// unknown one.
func mealTypeGone(err error) error {
	if errors.Is(err, ErrMealTypeNotFound) {
		return &InvalidEntryError{Problems: []diagnostics.Diagnostic[string]{{
			Severity: diagnostics.Error, Location: "mealTypeId", Message: "Choose a meal type.",
		}}}
	}
	return err
}
