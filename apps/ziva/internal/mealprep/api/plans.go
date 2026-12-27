package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

type planRow struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Current      bool      `json:"current"`
	DayCount     int       `json:"dayCount"`
	RecipeCount  int       `json:"recipeCount"`
	WarningCount int       `json:"warningCount"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// planDocument is read and written whole, so a document read can be sent back
// with its changes. id, current and addedId are ignored on the way in: the path
// names the plan, and the current plan has its own endpoint.
type planDocument struct {
	ID        int64             `json:"id" readOnly:"true"`
	Revision  int64             `json:"revision"`
	Name      string            `json:"name"`
	Current   bool              `json:"current" readOnly:"true"`
	Days      []planDay         `json:"days" nullable:"false"`
	CookOrder []domain.RecipeID `json:"cookOrder" nullable:"false"`
	AddedID   int64             `json:"addedId,omitempty" readOnly:"true" doc:"The ID of the day or meal just added, only in the answer to adding one"`
}

// planDay and planMeal have an ID in every answer. It is optional because a new
// one is sent without.
type planDay struct {
	ID    int64      `json:"id,omitempty" minimum:"1" doc:"Names the day for good. Send it back to keep the day; a day without one is new"`
	Label string     `json:"label"`
	Meals []planMeal `json:"meals" nullable:"false"`
}

type planMeal struct {
	ID              int64            `json:"id,omitempty" minimum:"1" doc:"Names the meal for good, on whichever day of the plan. Send it back to keep the meal; a meal without one is new"`
	MealTypeID      int64            `json:"mealTypeId"`
	RecipeID        *domain.RecipeID `json:"recipeId" nullable:"true"`
	PlaceholderName string           `json:"placeholderName,omitempty"`
	Servings        float64          `json:"servings"`
}

type plansOutput struct {
	Body []planRow
}

type planOutput struct {
	Body planDocument
}

type planPath struct {
	ID int64 `path:"id"`
}

type createPlanInput struct {
	requestkeyapi.Input
	Body struct {
		Name string `json:"name"`
	}
}

type savePlanInput struct {
	ID   int64 `path:"id"`
	Body planDocument
}

// duplicatePlanInput has an optional body, because the copy's name is all it
// could say.
type duplicatePlanInput struct {
	requestkeyapi.Input
	ID   int64 `path:"id"`
	Body *struct {
		Name *string `json:"name,omitempty"`
	}
}

// currentPlan says which plan is current. A null planId means none is.
type currentPlan struct {
	PlanID *int64 `json:"planId" nullable:"true"`
}

type currentPlanOutput struct {
	Body currentPlan
}

type setCurrentPlanInput struct {
	Body currentPlan
}

func registerPlans(api huma.API, plans *app.Plans) {
	huma.Register(api, huma.Operation{
		OperationID: "list-plans",
		Method:      http.MethodGet,
		Path:        "/plans",
		Summary:     "List the plans, most recently changed first",
		Tags:        []string{tag},
	}, func(ctx context.Context, _ *struct{}) (*plansOutput, error) {
		list, err := plans.List(ctx)
		if err != nil {
			return nil, err
		}
		body := make([]planRow, 0, len(list))
		for _, p := range list {
			body = append(body, planRow(p))
		}
		return &plansOutput{Body: body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-plan",
		Method:        http.MethodPost,
		Path:          "/plans",
		Summary:       "Create an empty plan",
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *createPlanInput) (*planOutput, error) {
		return planResult(plans.Create(ctx, input.Key(), input.Body.Name))
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-plan",
		Method:      http.MethodGet,
		Path:        "/plans/{id}",
		Summary:     "Read a whole plan",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *planPath) (*planOutput, error) {
		return planResult(plans.Get(ctx, input.ID))
	})

	huma.Register(api, huma.Operation{
		OperationID: "save-plan",
		Method:      http.MethodPut,
		Path:        "/plans/{id}",
		Summary:     "Replace a whole plan",
		Description: "Days and meals sent with their ID stay the same ones, wherever they are now. Those without an ID are new, and those left out are deleted. " +
			"An ID that is unknown, repeated or from another plan is refused.",
		Tags:   []string{tag},
		Errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *savePlanInput) (*planOutput, error) {
		return planResult(plans.Save(ctx, input.Body.plan(input.ID)))
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-plan",
		Method:        http.MethodDelete,
		Path:          "/plans/{id}",
		Summary:       "Delete a plan",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound},
	}, func(ctx context.Context, input *planPath) (*struct{}, error) {
		return nil, planError(plans.Delete(ctx, input.ID))
	})

	huma.Register(api, huma.Operation{
		OperationID:   "duplicate-plan",
		Method:        http.MethodPost,
		Path:          "/plans/{id}/duplicate",
		Summary:       "Copy a plan into a new plan that isn't current",
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusNotFound, http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *duplicatePlanInput) (*planOutput, error) {
		var name *string
		if input.Body != nil {
			name = input.Body.Name
		}
		return planResult(plans.Duplicate(ctx, input.Key(), input.ID, name))
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-current-plan",
		Method:      http.MethodGet,
		Path:        "/current-plan",
		Summary:     "Read which plan is current",
		Tags:        []string{tag},
	}, func(ctx context.Context, _ *struct{}) (*currentPlanOutput, error) {
		id, err := plans.Current(ctx)
		if err != nil {
			return nil, err
		}
		return &currentPlanOutput{Body: currentPlan{PlanID: id}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-current-plan",
		Method:      http.MethodPut,
		Path:        "/current-plan",
		Summary:     "Set which plan is current, or that none is",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *setCurrentPlanInput) (*currentPlanOutput, error) {
		if err := plans.SetCurrent(ctx, input.Body.PlanID); err != nil {
			return nil, planError(err)
		}
		return &currentPlanOutput{Body: input.Body}, nil
	})
}

func planResult(plan app.Plan, err error) (*planOutput, error) {
	if err != nil {
		return nil, planError(err)
	}
	return &planOutput{Body: documentOf(plan)}, nil
}

// planError gives a use case's error its HTTP status. Anything else is a 500.
func planError(err error) error {
	if refused := requestkeyapi.Problem(err); refused != nil {
		return refused
	}
	var invalid *app.InvalidPlanError
	var missing *app.PlanPartNotFoundError
	switch {
	case errors.Is(err, app.ErrPlanNotFound):
		return huma.Error404NotFound("this plan doesn't exist")
	case errors.As(err, &missing):
		return huma.Error404NotFound(missing.Error())
	case errors.Is(err, app.ErrStalePlan):
		return huma.Error409Conflict("this plan changed since it was read")
	case errors.As(err, &invalid):
		details := make([]error, 0, len(invalid.Problems))
		for _, problem := range invalid.Problems {
			details = append(details, &huma.ErrorDetail{Message: problem.Message, Location: problem.Location})
		}
		return huma.Error422UnprocessableEntity(invalid.Error(), details...)
	default:
		return err
	}
}

func documentOf(plan app.Plan) planDocument {
	days := make([]planDay, 0, len(plan.Days))
	for _, day := range plan.Days {
		meals := make([]planMeal, 0, len(day.Meals))
		for _, meal := range day.Meals {
			meals = append(meals, planMeal(meal))
		}
		days = append(days, planDay{ID: day.ID, Label: day.Label, Meals: meals})
	}
	return planDocument{
		ID:        plan.ID,
		Revision:  plan.Revision,
		Name:      plan.Name,
		Current:   plan.Current,
		Days:      days,
		CookOrder: plan.CookOrder,
	}
}

// plan returns the submitted document as the plan with the given id.
func (d *planDocument) plan(id int64) app.Plan {
	days := make([]app.PlanDay, 0, len(d.Days))
	for _, day := range d.Days {
		meals := make([]app.PlanMeal, 0, len(day.Meals))
		for _, meal := range day.Meals {
			meals = append(meals, app.PlanMeal(meal))
		}
		days = append(days, app.PlanDay{ID: day.ID, Label: day.Label, Meals: meals})
	}
	return app.Plan{ID: id, Revision: d.Revision, Name: d.Name, Days: days, CookOrder: d.CookOrder}
}
