package cli

import (
	"context"
	"strings"
)

var (
	listDailyGoals    = Operation{"list-daily-goals", "GET", "/daily-goals"}
	setDailyGoal      = Operation{"set-daily-goal", "PUT", "/daily-goals/{start}"}
	setOneDayGoal     = Operation{"set-one-day-goal", "PUT", "/intake-days/{date}/goal"}
	removeOneDayGoal  = Operation{"remove-one-day-goal", "DELETE", "/intake-days/{date}/goal"}
	getGoalTolerances = Operation{"get-goal-tolerances", "GET", "/goal-tolerances"}
	setGoalTolerances = Operation{"set-goal-tolerances", "PUT", "/goal-tolerances"}
)

const goalInput = `Give one of these, not both:
  sameEveryDay  the goal of every day: calories (kcal), protein, carbs and fat (g)
  byWeekday     an object with monday, tuesday, wednesday, thursday, friday,
                saturday and sunday, each with those four values`

// regularGoalBody is goalInput as the API's innermost fields.
var regularGoalBody = func() []string {
	ways := []string{"sameEveryDay"}
	for _, day := range strings.Fields("monday tuesday wednesday thursday friday saturday sunday") {
		ways = append(ways, "byWeekday."+day)
	}
	var fields []string
	for _, way := range ways {
		for _, value := range goalValues {
			fields = append(fields, way+"."+value.Name)
		}
	}
	return fields
}()

// goalValues are the four values of a goal, as options.
var goalValues = []Param{
	{Name: "calories", Kind: Decimal, Required: true, Help: "kcal"},
	{Name: "protein", Kind: Decimal, Required: true, Help: "g"},
	{Name: "carbs", Kind: Decimal, Required: true, Help: "g"},
	{Name: "fat", Kind: Decimal, Required: true, Help: "g"},
}

var toleranceValues = []Param{
	{Name: "calories-percent", Kind: Decimal, Required: true, Help: "Percent of the calorie goal, either side of it"},
	{Name: "protein-grams", Kind: Decimal, Required: true, Help: "g below the protein goal"},
	{Name: "fat-grams", Kind: Decimal, Required: true, Help: "g, either side of the fat goal"},
}

var goalCommands = []Command{
	{
		Name:     "goals list",
		Summary:  "List every version of the regular daily goal. A date uses the latest one starting on or before it.",
		Examples: []string{"ziva-cli goals list"},
		Uses:     []Use{{Operation: listDailyGoals}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.ReadList(ctx, listDailyGoals, nil, nil, "versions")
		},
	},
	{
		Name:    "goals set",
		Summary: "Set the regular daily goal from a date on, replacing a version that starts then, and return every version.",
		Options: []Param{{Name: "from", Kind: Date, Required: true, Help: "The first date the goal applies to"}},
		Input:   goalInput,
		Examples: []string{
			`printf '%s' '{"sameEveryDay":{"calories":2000,"protein":100,"carbs":220,"fat":70}}' | ziva-cli goals set --from 2026-03-09`,
			"ziva-cli goals set --from 2026-03-09 < goal.json",
		},
		Uses: []Use{{setDailyGoal, append([]string{"start"}, regularGoalBody...)}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			goal, err := call.ReadObject()
			if err != nil {
				return nil, err
			}
			return call.ReadList(ctx, setDailyGoal, map[string]string{"start": call.Text("from")}, goal, "versions")
		},
	},
	{
		Name:     "goals set-day",
		Summary:  "Set the goal of one date alone, used instead of the regular one, and return the intake day.",
		Args:     []Param{dateArg},
		Options:  goalValues,
		Examples: []string{"ziva-cli goals set-day 2026-03-14 --calories 2500 --protein 110 --carbs 290 --fat 90"},
		Uses:     []Use{{setOneDayGoal, []string{"date", "calories", "protein", "carbs", "fat"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body := map[string]float64{}
			for _, value := range goalValues {
				body[value.Name] = call.Decimal(value.Name)
			}
			return call.Send(ctx, setOneDayGoal, map[string]string{"date": call.Text("date")}, body)
		},
	},
	{
		Name:     "goals remove-day",
		Summary:  "Remove the goal of one date alone, so that the regular goal applies again, and return the intake day. Needs no --yes.",
		Args:     []Param{dateArg},
		Examples: []string{"ziva-cli goals remove-day 2026-03-14"},
		Uses:     []Use{{removeOneDayGoal, []string{"date"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, removeOneDayGoal, map[string]string{"date": call.Text("date")}, nil)
		},
	},
	{
		Name:     "goals get-tolerances",
		Summary:  "Read how far from the daily goal still counts as hitting it.",
		Examples: []string{"ziva-cli goals get-tolerances"},
		Uses:     []Use{{Operation: getGoalTolerances}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, getGoalTolerances, nil, nil)
		},
	},
	{
		Name:     "goals set-tolerances",
		Summary:  "Set the tolerances of every date, past ones too, and return them.",
		Options:  toleranceValues,
		Examples: []string{"ziva-cli goals set-tolerances --calories-percent 5 --protein-grams 5 --fat-grams 10"},
		Uses:     []Use{{setGoalTolerances, []string{"caloriesPercent", "proteinGrams", "fatGrams"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, setGoalTolerances, nil, map[string]float64{
				"caloriesPercent": call.Decimal("calories-percent"),
				"proteinGrams":    call.Decimal("protein-grams"),
				"fatGrams":        call.Decimal("fat-grams"),
			})
		},
	},
}
