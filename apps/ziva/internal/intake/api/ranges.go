package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

type intakeDaySummary struct {
	Date       string            `json:"date" format:"date"`
	Totals     intakeMacros      `json:"totals"`
	Goal       *intakeMacros     `json:"goal,omitempty" doc:"The Daily goal in force on the date; left out before any goal"`
	OneDayGoal bool              `json:"oneDayGoal" doc:"Whether goal was set for this date alone, in place of the regular one"`
	GoalStatus *intakeGoalStatus `json:"goalStatus,omitempty" doc:"Where the totals are against the goal ranges, within the tolerances as they are now; carbs have no range. Left out with the goal"`
	// MissingCalories is true when an entry would carry a warning in the day read
	// in full.
	MissingCalories bool `json:"missingCalories" doc:"Whether any entry of the day lacks its calories, so that the totals are lower than what was eaten"`
}

type intakeDayRange struct {
	Days []intakeDaySummary `json:"days" nullable:"false" doc:"One for every date of the range, in order, also those with no entries"`
}

type intakeDayRangeOutput struct {
	Body intakeDayRange
}

func toSummary(day domain.Day) intakeDaySummary {
	full := toDay(day)
	return intakeDaySummary{
		Date: full.Date, Totals: full.Totals, Goal: full.Goal, OneDayGoal: full.OneDayGoal,
		GoalStatus: full.GoalStatus, MissingCalories: day.MissingCalories(),
	}
}

func registerRanges(api huma.API, days *app.Days) {
	huma.Register(api, huma.Operation{
		OperationID: "list-intake-days", Method: http.MethodGet, Path: "/intake-days",
		Summary: "Read a range of intake days, one row per date: totals, goal and goal range status, without the entries", Tags: []string{tag},
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		From string `query:"from" required:"true" doc:"The first date of the range, YYYY-MM-DD"`
		To   string `query:"to" required:"true" doc:"The last date of the range, YYYY-MM-DD; at most 92 days, both ends counted"`
	}) (*intakeDayRangeOutput, error) {
		found, err := days.Range(ctx, input.From, input.To)
		var invalid *app.InvalidRangeError
		switch {
		case errors.As(err, &invalid):
			details := make([]error, 0, len(invalid.Problems))
			for _, problem := range invalid.Problems {
				details = append(details, &huma.ErrorDetail{Location: problem.Location, Message: problem.Message})
			}
			return nil, huma.Error422UnprocessableEntity("The range can't be read.", details...)
		case errors.Is(err, app.ErrInvalidDate):
			return nil, huma.Error422UnprocessableEntity("Use a calendar date written as YYYY-MM-DD.")
		case err != nil:
			return nil, err
		}
		out := make([]intakeDaySummary, 0, len(found))
		for _, day := range found {
			out = append(out, toSummary(day))
		}
		return &intakeDayRangeOutput{Body: intakeDayRange{Days: out}}, nil
	})
}
