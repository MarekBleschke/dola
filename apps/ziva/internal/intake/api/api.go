// Package api is intake's HTTP adapter. Handlers stay thin: decode, call a use
// case, map the result. Intake is online-only: the service worker caches none
// of it.
package api

import (
	"context"
	"errors"
	"math"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

const tag = "intake"

type intakeMacros struct {
	Calories float64 `json:"calories" doc:"kcal"`
	Protein  float64 `json:"protein" doc:"g"`
	Carbs    float64 `json:"carbs" doc:"g"`
	Fat      float64 `json:"fat" doc:"g"`
}

func toMacros(m domain.Macros) intakeMacros {
	return intakeMacros{Calories: m.Calories, Protein: m.Protein, Carbs: m.Carbs, Fat: m.Fat}
}

type intakeEntry struct {
	ID         int64              `json:"id"`
	MealTypeID int64              `json:"mealTypeId"`
	Kind       string             `json:"kind" enum:"calorie,food,recipe" doc:"A calorie entry is typed by hand; a food entry is a food in some amount; a recipe entry is a recipe in some servings"`
	Name       string             `json:"name" doc:"As typed, or the food's or recipe's name as copied"`
	PlanName   string             `json:"planName,omitempty" doc:"The name of the plan the entry was copied from, as it was then; left out when it wasn't copied from a plan"`
	Calories   *float64           `json:"calories,omitempty" doc:"kcal, as typed; calorie entries only, and left out while unknown (a placeholder copied from a plan), which warns"`
	Protein    *float64           `json:"protein,omitempty" doc:"g, as typed; left out when it wasn't, and on food entries"`
	Carbs      *float64           `json:"carbs,omitempty" doc:"g, as typed; left out when it wasn't, and on food entries"`
	Fat        *float64           `json:"fat,omitempty" doc:"g, as typed; left out when it wasn't, and on food entries"`
	Food       *intakeFoodEntry   `json:"food,omitempty" doc:"Food entries only: the food as copied, and the amount eaten"`
	Recipe     *intakeRecipeEntry `json:"recipe,omitempty" doc:"Recipe entries only: the recipe's macros per serving as copied, and the servings eaten"`
	Macros     intakeMacros       `json:"macros" doc:"What the entry adds to its day: missing values count as 0, so a recipe entry with unknown macros or a calorie entry with no kcal adds nothing"`
	Warnings   []intakeWarning    `json:"warnings,omitempty" doc:"What makes the entry's macros untrustworthy; left out when nothing does"`
}

type intakeWarning struct {
	Code    string `json:"code" enum:"unknown_macros,unknown_kcal" doc:"unknown_macros: a recipe entry whose macros are unknown, which adds nothing until its kcal are typed by hand. unknown_kcal: a calorie entry with no kcal yet (a placeholder copied from a plan), which adds nothing until they are typed"`
	Message string `json:"message"`
}

type intakePortion struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount" doc:"In the basis unit"`
}

type intakeFoodEntry struct {
	FoodID   int64           `json:"foodId,omitempty" doc:"The food it was copied from, for reference only: the entry never changes with it"`
	Basis    string          `json:"basis" enum:"g,ml"`
	Per100   intakeMacros    `json:"per100" doc:"The copied macros per 100 of the basis unit"`
	Portions []intakePortion `json:"portions" nullable:"false" doc:"The food's portions as copied"`
	Amount   float64         `json:"amount" doc:"In unit"`
	Unit     string          `json:"unit" doc:"The basis unit or the name of one of the portions"`
}

func toEntry(e domain.Entry) intakeEntry {
	entry := intakeEntry{ID: int64(e.ID), MealTypeID: int64(e.MealTypeID), Name: e.Name(), PlanName: e.PlanName, Macros: toMacros(e.Macros())}
	for _, warning := range e.Warnings() {
		entry.Warnings = append(entry.Warnings, intakeWarning{Code: string(warning.Code), Message: warning.Message})
	}
	entry.Kind = string(e.Kind())
	switch e.Kind() {
	case domain.KindFood:
		f := e.Food
		portions := make([]intakePortion, 0, len(f.Portions))
		for _, portion := range f.Portions {
			portions = append(portions, intakePortion{Name: portion.Name, Amount: portion.Amount})
		}
		entry.Food = &intakeFoodEntry{
			FoodID: int64(f.FoodID), Basis: f.Basis, Per100: toMacros(f.Per100),
			Portions: portions, Amount: f.Amount, Unit: f.Unit,
		}
	case domain.KindRecipe:
		r := e.Recipe
		entry.Recipe = &intakeRecipeEntry{RecipeID: int64(r.RecipeID), Servings: r.Servings}
		if r.PerServing != nil {
			perServing := toMacros(*r.PerServing)
			entry.Recipe.PerServing = &perServing
		}
	case domain.KindCalorie:
		c := e.Calorie
		entry.Calories, entry.Protein, entry.Carbs, entry.Fat = c.Calories, c.Protein, c.Carbs, c.Fat
	}
	return entry
}

type intakeMealType struct {
	MealTypeID int64         `json:"mealTypeId"`
	Name       string        `json:"name"`
	Entries    []intakeEntry `json:"entries" nullable:"false" doc:"In the order they were added"`
	Totals     intakeMacros  `json:"totals"`
}

type intakeDay struct {
	Date       string           `json:"date" format:"date"`
	MealTypes  []intakeMealType `json:"mealTypes" nullable:"false" doc:"Every meal type, in the meal types' order"`
	Totals     intakeMacros     `json:"totals"`
	Goal       *intakeMacros    `json:"goal,omitempty" doc:"The Daily goal in force on the date; left out before any goal"`
	OneDayGoal bool             `json:"oneDayGoal" doc:"Whether goal was set for this date alone, in place of the regular one"`
	Remaining  *intakeMacros    `json:"remaining,omitempty" doc:"Goal minus totals, negative where the day is over; left out with the goal"`
	// GoalStatus has no carbs: they have no goal range.
	GoalStatus *intakeGoalStatus `json:"goalStatus,omitempty" doc:"Where the totals are against the goal ranges, within the tolerances as they are now; carbs have no range. Left out with the goal"`
}

type intakeGoalStatus struct {
	Calories string `json:"calories" enum:"below,in,above"`
	Protein  string `json:"protein" enum:"below,in" doc:"Protein is a minimum: no amount over the goal counts against the day"`
	Fat      string `json:"fat" enum:"below,in,above"`
}

type dayOutput struct {
	Body intakeDay
}

func toDay(day domain.Day) intakeDay {
	groups := make([]intakeMealType, 0, len(day.Groups))
	for _, group := range day.Groups {
		entries := make([]intakeEntry, 0, len(group.Entries))
		for _, e := range group.Entries {
			entries = append(entries, toEntry(e))
		}
		groups = append(groups, intakeMealType{
			MealTypeID: int64(group.MealType.ID), Name: group.MealType.Name,
			Entries: entries, Totals: toMacros(group.Totals),
		})
	}
	out := intakeDay{Date: string(day.Date), MealTypes: groups, Totals: toMacros(day.Totals), OneDayGoal: day.OneDayGoal}
	if day.Goal != nil {
		goal, remaining := toMacros(*day.Goal), toMacros(*day.Remaining)
		out.Goal, out.Remaining = &goal, &remaining
		s := day.Status
		out.GoalStatus = &intakeGoalStatus{Calories: string(s.Calories), Protein: string(s.Protein), Fat: string(s.Fat)}
	}
	return out
}

// CalorieEntryDraft is a calorie entry as submitted. It is lenient: the use
// case reports every problem at once. It's exported because huma skips the
// fields of an unexported embedded struct.
type CalorieEntryDraft struct {
	Name     string   `json:"name,omitempty"`
	Calories *float64 `json:"calories,omitempty" doc:"kcal"`
	Protein  *float64 `json:"protein,omitempty" doc:"g; left out when unknown, which counts as 0"`
	Carbs    *float64 `json:"carbs,omitempty" doc:"g; left out when unknown, which counts as 0"`
	Fat      *float64 `json:"fat,omitempty" doc:"g; left out when unknown, which counts as 0"`
}

// toDomain leaves missing calories nil, which the use case refuses: only a
// copied placeholder has no kcal.
func (d CalorieEntryDraft) toDomain() domain.CalorieEntry {
	return domain.CalorieEntry{Name: d.Name, Calories: d.Calories, Protein: d.Protein, Carbs: d.Carbs, Fat: d.Fat}
}

type newCalorieEntry struct {
	MealTypeID int64 `json:"mealTypeId,omitempty"`
	CalorieEntryDraft
}

// FoodAmount is how much of a food was eaten, as submitted.
type FoodAmount struct {
	Amount *float64 `json:"amount,omitempty" doc:"Above 0, in unit"`
	Unit   string   `json:"unit,omitempty" doc:"The food's basis unit (g or ml) or the name of one of its portions"`
}

func (a FoodAmount) amount() float64 {
	// A missing amount can't be counted, so it's refused like a wrong number.
	if a.Amount == nil {
		return math.NaN()
	}
	return *a.Amount
}

// newFoodEntry names its food one of three ways: foodId, catalogKey or
// newFood. The use case refuses none or more than one.
type newFoodEntry struct {
	MealTypeID int64 `json:"mealTypeId,omitempty"`
	FoodID     int64 `json:"foodId,omitempty" doc:"The food to copy into the entry"`
	// CatalogKey is a string rather than a pointer, as no key is empty.
	CatalogKey string         `json:"catalogKey,omitempty" doc:"A Catalog product to copy into the entry, in place of foodId. Saving copies it into a food, or reuses the food copied from it before"`
	NewFood    *IntakeNewFood `json:"newFood,omitempty" doc:"A food to create and copy into the entry, in place of foodId or catalogKey, such as a custom food's. Saving always creates it, even when a food has its name"`
	FoodAmount
}

func (e newFoodEntry) reference() app.FoodReference {
	ref := app.FoodReference{ID: domain.FoodID(e.FoodID), CatalogKey: e.CatalogKey}
	if n := e.NewFood; n != nil {
		m := n.Macros
		ref.New = &app.NewFood{Name: n.Name, Basis: n.Basis, Macros: domain.Macros{Calories: m.Calories, Protein: m.Protein, Carbs: m.Carbs, Fat: m.Fat}}
		if n.Portion != nil {
			ref.New.Portion = &domain.Portion{Name: n.Portion.Name, Amount: n.Portion.Amount}
		}
	}
	return ref
}

// IntakeNewFood is a food described in intake. It is lenient: meal prep
// reports its problems, located under newFood. It's exported for its schema
// name, which leaves meal prep's NewFood alone.
type IntakeNewFood struct {
	Name    string         `json:"name,omitempty"`
	Basis   string         `json:"basis" enum:"g,ml" doc:"Macros are per 100 g or per 100 ml"`
	Macros  intakeMacros   `json:"macros" doc:"Per 100 of the basis unit"`
	Portion *intakePortion `json:"portion,omitempty" doc:"A named measure in the basis unit, such as the grams in one of the food's unit"`
}

type mealTypeChoice struct {
	MealTypeID int64 `json:"mealTypeId,omitempty"`
}

type dateInput struct {
	Date string `path:"date" doc:"A calendar date, YYYY-MM-DD"`
}

type entryInput struct {
	Date string `path:"date" doc:"The entry's calendar date, YYYY-MM-DD"`
	ID   int64  `path:"id"`
}

// dayResult maps what a use case returned onto the API's answer.
func dayResult(day domain.Day, err error) (*dayOutput, error) {
	if problem := requestkeyapi.Problem(err); problem != nil {
		return nil, problem
	}
	var invalid *app.InvalidEntryError
	var invalidGoal *app.InvalidGoalError
	switch {
	case err == nil:
		return &dayOutput{Body: toDay(day)}, nil
	case errors.As(err, &invalid):
		details := make([]error, 0, len(invalid.Problems))
		for _, problem := range invalid.Problems {
			details = append(details, &huma.ErrorDetail{Location: problem.Location, Message: problem.Message})
		}
		return nil, huma.Error422UnprocessableEntity("The entry can't be saved.", details...)
	case errors.As(err, &invalidGoal):
		return nil, refusedGoal(invalidGoal)
	case errors.Is(err, app.ErrInvalidDate):
		return nil, huma.Error422UnprocessableEntity("Use a calendar date written as YYYY-MM-DD.")
	case errors.Is(err, app.ErrEntryNotFound):
		return nil, huma.Error404NotFound("There is no such entry on that date.")
	default:
		return nil, err
	}
}

// Register adds intake's operations to the shared API, under its own tag.
func Register(api huma.API, days *app.Days, goals *app.Goals) {
	doc := api.OpenAPI()
	doc.Tags = append(doc.Tags, &huma.Tag{Name: tag, Description: "Intake: what was eaten on each date"})

	huma.Register(api, huma.Operation{
		OperationID: "get-intake-day", Method: http.MethodGet, Path: "/intake-days/{date}",
		Summary: "Read an intake day: its entries grouped by meal type, and totals", Tags: []string{tag},
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *dateInput) (*dayOutput, error) {
		return dayResult(days.Day(ctx, input.Date))
	})

	huma.Register(api, huma.Operation{
		OperationID: "add-intake-entry", Method: http.MethodPost, Path: "/intake-days/{date}/entries",
		Summary: "Add a calorie entry to a meal type of an intake day", Tags: []string{tag},
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Date string `path:"date" doc:"A calendar date, YYYY-MM-DD"`
		Body newCalorieEntry
	}) (*dayOutput, error) {
		return dayResult(days.AddCalorieEntry(ctx, input.Key(), input.Date, domain.MealTypeID(input.Body.MealTypeID), input.Body.toDomain()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "save-intake-entry", Method: http.MethodPut, Path: "/intake-days/{date}/entries/{id}",
		Summary: "Replace what was typed for a calorie entry; its meal type stays. Food entries change their amount instead", Tags: []string{tag},
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Date string `path:"date" doc:"The entry's calendar date, YYYY-MM-DD"`
		ID   int64  `path:"id"`
		Body CalorieEntryDraft
	}) (*dayOutput, error) {
		return dayResult(days.UpdateCalorieEntry(ctx, input.Date, domain.EntryID(input.ID), input.Body.toDomain()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "add-intake-food-entry", Method: http.MethodPost, Path: "/intake-days/{date}/food-entries",
		Summary: "Add a food entry, copying the food, to a meal type of an intake day; a Catalog product or a new food becomes a food then", Tags: []string{tag},
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Date string `path:"date" doc:"A calendar date, YYYY-MM-DD"`
		Body newFoodEntry
	}) (*dayOutput, error) {
		body := input.Body
		return dayResult(days.AddFoodEntry(ctx, input.Key(), input.Date, domain.MealTypeID(body.MealTypeID), body.reference(), body.amount(), body.Unit))
	})

	huma.Register(api, huma.Operation{
		OperationID: "change-intake-food-amount", Method: http.MethodPut, Path: "/intake-days/{date}/food-entries/{id}",
		Summary: "Change a food entry's amount or unit, counted from its copy of the food", Tags: []string{tag},
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Date string `path:"date" doc:"The entry's calendar date, YYYY-MM-DD"`
		ID   int64  `path:"id"`
		Body FoodAmount
	}) (*dayOutput, error) {
		return dayResult(days.ChangeFoodAmount(ctx, input.Date, domain.EntryID(input.ID), input.Body.amount(), input.Body.Unit))
	})

	huma.Register(api, huma.Operation{
		OperationID: "move-intake-entry", Method: http.MethodPut, Path: "/intake-days/{date}/entries/{id}/meal-type",
		Summary: "Move an entry to another meal type of the same day", Tags: []string{tag},
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Date string `path:"date" doc:"The entry's calendar date, YYYY-MM-DD"`
		ID   int64  `path:"id"`
		Body mealTypeChoice
	}) (*dayOutput, error) {
		return dayResult(days.MoveEntry(ctx, input.Date, domain.EntryID(input.ID), domain.MealTypeID(input.Body.MealTypeID)))
	})

	huma.Register(api, huma.Operation{
		OperationID: "remove-intake-entry", Method: http.MethodDelete, Path: "/intake-days/{date}/entries/{id}",
		Summary: "Remove an entry from its intake day", Tags: []string{tag},
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *entryInput) (*dayOutput, error) {
		return dayResult(days.RemoveEntry(ctx, input.Date, domain.EntryID(input.ID)))
	})

	huma.Register(api, huma.Operation{
		OperationID: "clear-intake-day", Method: http.MethodDelete, Path: "/intake-days/{date}/entries",
		Summary: "Clear an intake day: remove every entry on it, in every meal type", Tags: []string{tag},
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *dateInput) (*dayOutput, error) {
		return dayResult(days.ClearDay(ctx, input.Date))
	})

	registerRanges(api, days)
	registerRecipeEntries(api, days)
	registerRecent(api, days)
	registerIntakeCopies(api, days)
	registerGoals(api, days, goals)
	registerTolerances(api, goals)
}
