package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

// The operations that change one day or meal of a plan. Each answers with the
// whole plan as it became.

// smallChange describes what they all do about the revision.
const smallChange = "Needs no revision: the change applies to the plan as it is now. It raises the revision, so a whole save of an older one is refused."

// PlanDayPath is embedded in the input of an operation on one day. It is exported
// because huma leaves out the fields of an unexported embedded struct.
type PlanDayPath struct {
	ID    int64 `path:"id"`
	DayID int64 `path:"dayId"`
}

// PlanMealPath is PlanDayPath for one meal.
type PlanMealPath struct {
	ID     int64 `path:"id"`
	MealID int64 `path:"mealId"`
}

// newPlanMeal is a planMeal that has no ID yet.
type newPlanMeal struct {
	MealTypeID      int64            `json:"mealTypeId"`
	RecipeID        *domain.RecipeID `json:"recipeId" nullable:"true" doc:"Null for a placeholder"`
	PlaceholderName string           `json:"placeholderName,omitempty" doc:"What a meal without a recipe is called"`
	Servings        float64          `json:"servings"`
}

func (m newPlanMeal) meal() app.PlanMeal {
	return app.PlanMeal{MealTypeID: m.MealTypeID, RecipeID: m.RecipeID, PlaceholderName: m.PlaceholderName, Servings: m.Servings}
}

type newPlanDay struct {
	Label string        `json:"label"`
	Meals []newPlanMeal `json:"meals,omitempty" nullable:"false" doc:"The day's meals. Default: none"`
	Place app.Placement `json:"place,omitempty" enum:"top,bottom,after" doc:"Where the day goes: before all days, after them all, or right after the day named by after. Default: bottom"`
	After *int64        `json:"after,omitempty" doc:"The ID of the day it goes after, with the place after"`
}

type dayPlace struct {
	Place app.Placement `json:"place" enum:"top,bottom,after" doc:"Where the day goes: before all days, after them all, or right after the day named by after"`
	After *int64        `json:"after,omitempty" doc:"The ID of the day it goes after, with the place after"`
}

type planMealChange struct {
	DayID           *int64           `json:"dayId,omitempty" doc:"The day of the plan to move the meal to"`
	MealTypeID      *int64           `json:"mealTypeId,omitempty"`
	RecipeID        *domain.RecipeID `json:"recipeId,omitempty" doc:"Also takes the place of a placeholder"`
	PlaceholderName *string          `json:"placeholderName,omitempty" doc:"Also takes the place of a recipe"`
	Servings        *float64         `json:"servings,omitempty"`
}

func registerPlanChanges(api huma.API, plans *app.Plans) {
	addErrors := []int{http.StatusNotFound, http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity}
	changeErrors := []int{http.StatusNotFound, http.StatusUnprocessableEntity}

	huma.Register(api, huma.Operation{
		OperationID:   "add-plan-day",
		Method:        http.MethodPost,
		Path:          "/plans/{id}/days",
		Summary:       "Add a day to a plan, with its meals",
		Description:   smallChange + " To duplicate a day, send its label and meals.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        addErrors,
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		ID   int64 `path:"id"`
		Body newPlanDay
	}) (*planOutput, error) {
		day := app.PlanDay{Label: input.Body.Label, Meals: make([]app.PlanMeal, 0, len(input.Body.Meals))}
		for _, meal := range input.Body.Meals {
			day.Meals = append(day.Meals, meal.meal())
		}
		return addedResult(plans.AddDay(ctx, input.Key(), input.ID, day, app.DayPlace{Place: input.Body.Place, After: input.Body.After}))
	})

	huma.Register(api, huma.Operation{
		OperationID: "rename-plan-day",
		Method:      http.MethodPatch,
		Path:        "/plans/{id}/days/{dayId}",
		Summary:     "Give a day of a plan another label",
		Description: smallChange,
		Tags:        []string{tag},
		Errors:      changeErrors,
	}, func(ctx context.Context, input *struct {
		PlanDayPath
		Body struct {
			Label string `json:"label"`
		}
	}) (*planOutput, error) {
		return planResult(plans.RenameDay(ctx, input.ID, input.DayID, input.Body.Label))
	})

	huma.Register(api, huma.Operation{
		OperationID: "move-plan-day",
		Method:      http.MethodPost,
		Path:        "/plans/{id}/days/{dayId}/move",
		Summary:     "Move a day of a plan, with its meals",
		Description: smallChange,
		Tags:        []string{tag},
		Errors:      changeErrors,
	}, func(ctx context.Context, input *struct {
		PlanDayPath
		Body dayPlace
	}) (*planOutput, error) {
		return planResult(plans.MoveDay(ctx, input.ID, input.DayID, app.DayPlace(input.Body)))
	})

	huma.Register(api, huma.Operation{
		OperationID: "remove-plan-day",
		Method:      http.MethodDelete,
		Path:        "/plans/{id}/days/{dayId}",
		Summary:     "Remove a day from a plan, with its meals",
		Description: smallChange,
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *PlanDayPath) (*planOutput, error) {
		return planResult(plans.RemoveDay(ctx, input.ID, input.DayID))
	})

	huma.Register(api, huma.Operation{
		OperationID:   "add-plan-meal",
		Method:        http.MethodPost,
		Path:          "/plans/{id}/days/{dayId}/meals",
		Summary:       "Add a meal to a day of a plan, after those of its meal type",
		Description:   smallChange,
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        addErrors,
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		PlanDayPath
		Body newPlanMeal
	}) (*planOutput, error) {
		return addedResult(plans.AddMeal(ctx, input.Key(), input.ID, input.DayID, input.Body.meal()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "change-plan-meal",
		Method:      http.MethodPatch,
		Path:        "/plans/{id}/meals/{mealId}",
		Summary:     "Change the given fields of a meal, or move it to another meal type or day of its plan",
		Description: smallChange,
		Tags:        []string{tag},
		Errors:      changeErrors,
	}, func(ctx context.Context, input *struct {
		PlanMealPath
		Body planMealChange
	}) (*planOutput, error) {
		return planResult(plans.ChangeMeal(ctx, input.ID, input.MealID, app.MealChange(input.Body)))
	})

	huma.Register(api, huma.Operation{
		OperationID: "remove-plan-meal",
		Method:      http.MethodDelete,
		Path:        "/plans/{id}/meals/{mealId}",
		Summary:     "Remove a meal from a plan",
		Description: smallChange,
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *PlanMealPath) (*planOutput, error) {
		return planResult(plans.RemoveMeal(ctx, input.ID, input.MealID))
	})
}

// addedResult is planResult for an add, which also says what the new ID is.
func addedResult(plan app.Plan, added int64, err error) (*planOutput, error) {
	output, err := planResult(plan, err)
	if err != nil {
		return nil, err
	}
	output.Body.AddedID = added
	return output, nil
}
