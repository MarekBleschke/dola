package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

// IntakeDayCopy names the intake day to copy, as submitted.
type IntakeDayCopy struct {
	FromDate string `json:"fromDate,omitempty" doc:"The calendar date to copy, YYYY-MM-DD"`
}

// IntakeMealCopy names the intake meal to copy and the meal type it goes to,
// as submitted.
type IntakeMealCopy struct {
	IntakeDayCopy
	FromMealTypeID int64 `json:"fromMealTypeId,omitempty" doc:"The meal type to copy"`
	MealTypeID     int64 `json:"mealTypeId,omitempty" doc:"The meal type to add to"`
}

func registerIntakeCopies(api huma.API, days *app.Days) {
	const description = "Each entry is copied with exactly the values it holds, its plan name included; " +
		"its food or recipe is not read again. Nothing already on the date is removed."

	huma.Register(api, huma.Operation{
		OperationID: "copy-intake-day", Method: http.MethodPost, Path: "/intake-days/{date}/day-copies",
		Summary: "Copy another intake day's entries onto this one, after what is there, and return this day", Tags: []string{tag},
		Description:   description,
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Date string `path:"date" doc:"The date to copy onto, YYYY-MM-DD"`
		Body IntakeDayCopy
	}) (*dayOutput, error) {
		return dayResult(days.CopyDay(ctx, input.Key(), input.Date, input.Body.FromDate))
	})

	huma.Register(api, huma.Operation{
		OperationID: "copy-intake-meal", Method: http.MethodPost, Path: "/intake-days/{date}/meal-copies",
		Summary: "Copy one meal type's entries from an intake day into a meal type of this one, after what is there, and return this day", Tags: []string{tag},
		Description:   description + " The dates or the meal types may be the same, but not both.",
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Date string `path:"date" doc:"The date to copy onto, YYYY-MM-DD"`
		Body IntakeMealCopy
	}) (*dayOutput, error) {
		body := input.Body
		return dayResult(days.CopyMeal(ctx, input.Key(), input.Date, domain.MealTypeID(body.MealTypeID), body.FromDate, domain.MealTypeID(body.FromMealTypeID)))
	})
}
