package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

// PlanCopy names the plan to copy, as submitted.
type PlanCopy struct {
	PlanID int64 `json:"planId,omitempty" doc:"The plan to copy"`
}

// PlanDayCopy names one day of a plan to copy, as submitted.
type PlanDayCopy struct {
	PlanCopy
	// A missing day names none, so it's refused like a day the plan hasn't got.
	DayID int64 `json:"dayId,omitempty" doc:"The ID of the plan day, as in the plan"`
}

// RegisterPlanCopies adds the operations that copy plans into intake.
func RegisterPlanCopies(api huma.API, copies *app.PlanCopies) {
	huma.Register(api, huma.Operation{
		OperationID: "copy-plan-day-into-intake", Method: http.MethodPost, Path: "/intake-days/{date}/plan-day-copies",
		Summary: "Copy one plan day onto an intake day, adding an entry for each of its meals after what is there", Tags: []string{tag},
		Description: "A recipe meal becomes a recipe entry of its servings, with the recipe's macros per serving as they are now; " +
			"a placeholder becomes a calorie entry of its name with no calories. Every entry carries the plan name, " +
			"and later changes to the plan or its recipes never change them.",
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Date string `path:"date" doc:"A calendar date, YYYY-MM-DD"`
		Body PlanDayCopy
	}) (*dayOutput, error) {
		return dayResult(copies.CopyDay(ctx, input.Key(), input.Date, domain.PlanID(input.Body.PlanID), domain.PlanDayID(input.Body.DayID)))
	})

	huma.Register(api, huma.Operation{
		OperationID: "copy-plan-into-intake", Method: http.MethodPost, Path: "/intake-days/{date}/plan-copies",
		Summary: "Copy a whole plan onto consecutive intake days from this date, and return this day", Tags: []string{tag},
		Description:   "Plan day 1 goes onto the date, day 2 onto the next date, and so on, each copied as a single plan day is.",
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Date string `path:"date" doc:"The date the plan's first day goes onto, YYYY-MM-DD"`
		Body PlanCopy
	}) (*dayOutput, error) {
		return dayResult(copies.CopyPlan(ctx, input.Key(), input.Date, domain.PlanID(input.Body.PlanID)))
	})
}
