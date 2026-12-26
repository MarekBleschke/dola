package api

import (
	"context"
	"errors"
	"math"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

// DailyGoalDraft is the four values of a Daily goal as submitted. It is lenient: the use case
// reports every problem at once. It's exported because huma names schemas by
// exported types.
type DailyGoalDraft struct {
	Calories *float64 `json:"calories,omitempty" doc:"kcal"`
	Protein  *float64 `json:"protein,omitempty" doc:"g"`
	Carbs    *float64 `json:"carbs,omitempty" doc:"g"`
	Fat      *float64 `json:"fat,omitempty" doc:"g"`
}

func (d DailyGoalDraft) toDomain() domain.Macros {
	return domain.Macros{Calories: submitted(d.Calories), Protein: submitted(d.Protein), Carbs: submitted(d.Carbs), Fat: submitted(d.Fat)}
}

// submitted is a number as sent. A missing one can't be counted, so it's
// refused like a wrong number.
func submitted(v *float64) float64 {
	if v == nil {
		return math.NaN()
	}
	return *v
}

// GoalWeekDraft is a goal for each weekday as submitted.
type GoalWeekDraft struct {
	Monday    DailyGoalDraft `json:"monday,omitempty"`
	Tuesday   DailyGoalDraft `json:"tuesday,omitempty"`
	Wednesday DailyGoalDraft `json:"wednesday,omitempty"`
	Thursday  DailyGoalDraft `json:"thursday,omitempty"`
	Friday    DailyGoalDraft `json:"friday,omitempty"`
	Saturday  DailyGoalDraft `json:"saturday,omitempty"`
	Sunday    DailyGoalDraft `json:"sunday,omitempty"`
}

// RegularGoalDraft is the regular goal as submitted, in one of its two ways.
type RegularGoalDraft struct {
	SameEveryDay *DailyGoalDraft `json:"sameEveryDay,omitempty" doc:"The goal of every day. Give this or byWeekday"`
	ByWeekday    *GoalWeekDraft  `json:"byWeekday,omitempty" doc:"A goal for each of the seven weekdays. Give this or sameEveryDay"`
}

func (d RegularGoalDraft) toDomain() domain.RegularGoal {
	var goal domain.RegularGoal
	if d.SameEveryDay != nil {
		same := d.SameEveryDay.toDomain()
		goal.SameEveryDay = &same
	}
	if w := d.ByWeekday; w != nil {
		goal.ByWeekday = &domain.Week{
			w.Monday.toDomain(), w.Tuesday.toDomain(), w.Wednesday.toDomain(), w.Thursday.toDomain(),
			w.Friday.toDomain(), w.Saturday.toDomain(), w.Sunday.toDomain(),
		}
	}
	return goal
}

type goalWeek struct {
	Monday    intakeMacros `json:"monday"`
	Tuesday   intakeMacros `json:"tuesday"`
	Wednesday intakeMacros `json:"wednesday"`
	Thursday  intakeMacros `json:"thursday"`
	Friday    intakeMacros `json:"friday"`
	Saturday  intakeMacros `json:"saturday"`
	Sunday    intakeMacros `json:"sunday"`
}

type dailyGoalVersion struct {
	Start        string        `json:"start" format:"date" doc:"The first date the goal applies to"`
	SameEveryDay *intakeMacros `json:"sameEveryDay,omitempty" doc:"The goal of every day; left out when it is by weekday"`
	ByWeekday    *goalWeek     `json:"byWeekday,omitempty" doc:"A goal for each weekday; left out when it is the same every day"`
}

func toGoalVersion(v domain.GoalVersion) dailyGoalVersion {
	out := dailyGoalVersion{Start: string(v.Start)}
	if v.Goal.SameEveryDay != nil {
		same := toMacros(*v.Goal.SameEveryDay)
		out.SameEveryDay = &same
	}
	if w := v.Goal.ByWeekday; w != nil {
		out.ByWeekday = &goalWeek{
			toMacros(w[0]), toMacros(w[1]), toMacros(w[2]), toMacros(w[3]), toMacros(w[4]), toMacros(w[5]), toMacros(w[6]),
		}
	}
	return out
}

type dailyGoals struct {
	Versions []dailyGoalVersion `json:"versions" nullable:"false" doc:"Earliest start first. A day uses the latest version starting on or before it"`
}

type dailyGoalsOutput struct {
	Body dailyGoals
}

func goalsResult(versions []domain.GoalVersion, err error) (*dailyGoalsOutput, error) {
	var invalid *app.InvalidGoalError
	switch {
	case err == nil:
		out := make([]dailyGoalVersion, 0, len(versions))
		for _, v := range versions {
			out = append(out, toGoalVersion(v))
		}
		return &dailyGoalsOutput{Body: dailyGoals{Versions: out}}, nil
	case errors.As(err, &invalid):
		return nil, refusedGoal(invalid)
	case errors.Is(err, app.ErrInvalidDate):
		return nil, huma.Error422UnprocessableEntity("Use a calendar date written as YYYY-MM-DD.")
	default:
		return nil, err
	}
}

func refusedGoal(invalid *app.InvalidGoalError) error {
	details := make([]error, 0, len(invalid.Problems))
	for _, problem := range invalid.Problems {
		details = append(details, &huma.ErrorDetail{Location: problem.Location, Message: problem.Message})
	}
	return huma.Error422UnprocessableEntity("The goal can't be saved.", details...)
}

func registerGoals(api huma.API, days *app.Days, goals *app.Goals) {
	huma.Register(api, huma.Operation{
		OperationID: "list-daily-goals", Method: http.MethodGet, Path: "/daily-goals",
		Summary: "Read every version of the Daily goal", Tags: []string{tag},
	}, func(ctx context.Context, _ *struct{}) (*dailyGoalsOutput, error) {
		return goalsResult(goals.List(ctx))
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-daily-goal", Method: http.MethodPut, Path: "/daily-goals/{start}",
		Summary: "Set the Daily goal from a date on, creating or replacing the version starting then", Tags: []string{tag},
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Start string `path:"start" doc:"The first date the goal applies to, YYYY-MM-DD"`
		Body  RegularGoalDraft
	}) (*dailyGoalsOutput, error) {
		return goalsResult(goals.Set(ctx, input.Start, input.Body.toDomain()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-one-day-goal", Method: http.MethodPut, Path: "/intake-days/{date}/goal",
		Summary: "Set the Daily goal of one date alone, used instead of the regular one", Tags: []string{tag},
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Date string `path:"date" doc:"A calendar date, YYYY-MM-DD"`
		Body DailyGoalDraft
	}) (*dayOutput, error) {
		return dayResult(days.SetOneDayGoal(ctx, input.Date, input.Body.toDomain()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "remove-one-day-goal", Method: http.MethodDelete, Path: "/intake-days/{date}/goal",
		Summary: "Remove the goal of one date alone, returning it to the regular Daily goal", Tags: []string{tag},
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *dateInput) (*dayOutput, error) {
		return dayResult(days.RemoveOneDayGoal(ctx, input.Date))
	})
}
