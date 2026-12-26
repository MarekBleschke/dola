package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

type goalTolerances struct {
	CaloriesPercent float64 `json:"caloriesPercent" doc:"Percent of the calorie goal, either side of it"`
	ProteinGrams    float64 `json:"proteinGrams" doc:"g below the protein goal; nothing above it counts against a day"`
	FatGrams        float64 `json:"fatGrams" doc:"g, either side of the fat goal"`
}

// GoalTolerancesDraft is the tolerances as submitted. Like DailyGoalDraft it is
// lenient, so that the use case reports every problem at once.
type GoalTolerancesDraft struct {
	CaloriesPercent *float64 `json:"caloriesPercent,omitempty" doc:"Percent of the calorie goal"`
	ProteinGrams    *float64 `json:"proteinGrams,omitempty" doc:"g"`
	FatGrams        *float64 `json:"fatGrams,omitempty" doc:"g"`
}

func (d GoalTolerancesDraft) toDomain() domain.Tolerances {
	return domain.Tolerances{CaloriesPercent: submitted(d.CaloriesPercent), ProteinGrams: submitted(d.ProteinGrams), FatGrams: submitted(d.FatGrams)}
}

type tolerancesOutput struct {
	Body goalTolerances
}

func tolerancesResult(tolerances domain.Tolerances, err error) (*tolerancesOutput, error) {
	var invalid *app.InvalidGoalError
	switch {
	case err == nil:
		return &tolerancesOutput{Body: goalTolerances(tolerances)}, nil
	case errors.As(err, &invalid):
		return nil, refusedGoal(invalid)
	default:
		return nil, err
	}
}

func registerTolerances(api huma.API, goals *app.Goals) {
	huma.Register(api, huma.Operation{
		OperationID: "get-goal-tolerances", Method: http.MethodGet, Path: "/goal-tolerances",
		Summary: "Read how far from the Daily goal still counts as hitting it", Tags: []string{tag},
	}, func(ctx context.Context, _ *struct{}) (*tolerancesOutput, error) {
		return tolerancesResult(goals.Tolerances(ctx))
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-goal-tolerances", Method: http.MethodPut, Path: "/goal-tolerances",
		Summary: "Set how far from the Daily goal still counts as hitting it, for every day", Tags: []string{tag},
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct{ Body GoalTolerancesDraft }) (*tolerancesOutput, error) {
		return tolerancesResult(goals.SetTolerances(ctx, input.Body.toDomain()))
	})
}
