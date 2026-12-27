package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// The commands that change one day or meal of a plan. They take no revision, and
// return the whole plan as it became.

var (
	addPlanDay     = Operation{"add-plan-day", "POST", "/plans/{id}/days"}
	renamePlanDay  = Operation{"rename-plan-day", "PATCH", "/plans/{id}/days/{dayId}"}
	movePlanDay    = Operation{"move-plan-day", "POST", "/plans/{id}/days/{dayId}/move"}
	removePlanDay  = Operation{"remove-plan-day", "DELETE", "/plans/{id}/days/{dayId}"}
	addPlanMeal    = Operation{"add-plan-meal", "POST", "/plans/{id}/days/{dayId}/meals"}
	changePlanMeal = Operation{"change-plan-meal", "PATCH", "/plans/{id}/meals/{mealId}"}
	removePlanMeal = Operation{"remove-plan-meal", "DELETE", "/plans/{id}/meals/{mealId}"}
)

var (
	oneDay  = Param{Name: "day", Kind: Positive, Required: true, Help: "The day's ID, from plans get"}
	oneMeal = Param{Name: "meal", Kind: Positive, Required: true, Help: "The meal's ID, from plans get"}
)

// dayPlaces are the options that say where a day goes.
func dayPlaces(bottom string) []Param {
	return []Param{
		{Name: "top", Kind: Switch, Help: "Before all days"},
		{Name: "bottom", Kind: Switch, Help: bottom},
		{Name: "after", Kind: Positive, Help: "Right after the day with this ID"},
	}
}

var planChangeCommands = []Command{
	{
		Name:    "plans add-day",
		Summary: "Add one day to a plan, with its meals, and return the plan with the day's ID in addedId.",
		Args:    []Param{planID},
		Options: append(dayPlaces("After all days, which is the default"), requestKeyOption),
		Input: `Fields:
  label  text, required
  meals  list of meals: mealTypeId (from meal-types list), servings above 0 and
         recipeId. recipeId is null for a meal without a recipe, which has a
         placeholderName instead. Leave meals out for an empty day

To copy a day, send its label and its meals from plans get without their ids.`,
		Examples: []string{
			`printf '%s' '{"label":"Sun"}' | ziva-cli plans add-day current`,
			`printf '%s' '{"label":"Tue","meals":[{"mealTypeId":1,"recipeId":12,"servings":2}]}' | ziva-cli plans add-day 3 --after 11`,
		},
		Uses: []Use{
			{addPlanDay, []string{
				"id", "label", "meals.mealTypeId", "meals.recipeId", "meals.placeholderName", "meals.servings",
				"place", "after", requestKeyField,
			}},
			currentPlanUse,
		},
		Run: runPlansAddDay,
	},
	{
		Name:     "plans rename-day",
		Summary:  "Give one day of a plan another label, and return the plan.",
		Args:     []Param{planID},
		Options:  []Param{oneDay, {Name: "label", Required: true, Help: "The new label"}},
		Examples: []string{"ziva-cli plans rename-day 3 --day 11 --label Saturday"},
		Uses:     []Use{{renamePlanDay, []string{"id", "dayId", "label"}}, currentPlanUse},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return changePlan(ctx, call, renamePlanDay, map[string]any{"label": call.Text("label")})
		},
	},
	{
		Name:    "plans move-day",
		Summary: "Move one day of a plan, with its meals, and return the plan.",
		Args:    []Param{planID},
		Options: append([]Param{oneDay}, dayPlaces("After all days")...),
		Examples: []string{
			"ziva-cli plans move-day 3 --day 11 --after 14",
			"ziva-cli plans move-day current --day 11 --top",
		},
		Uses: []Use{{movePlanDay, []string{"id", "dayId", "place", "after"}}, currentPlanUse},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body := map[string]any{}
			if err := putPlace(call, body); err != nil {
				return nil, err
			}
			if len(body) == 0 {
				return nil, wrongPlace(call)
			}
			return changePlan(ctx, call, movePlanDay, body)
		},
	},
	{
		Name:    "plans remove-day",
		Summary: "Remove one day from a plan, with its meals. Needs --yes when it has any.",
		Args:    []Param{planID},
		Options: withDeleteOptions(oneDay),
		Examples: []string{
			"ziva-cli plans remove-day 3 --day 11 --dry-run",
			"ziva-cli plans remove-day 3 --day 11 --yes",
		},
		Uses: []Use{{getPlan, []string{"id"}}, {removePlanDay, []string{"id", "dayId"}}, currentPlanUse},
		Run: runDelete(readPlanDayRemoval, func(ctx context.Context, call *Call) error {
			_, err := changePlan(ctx, call, removePlanDay, nil)
			return err
		}),
	},
	{
		Name:    "plans add-meal",
		Summary: "Add one meal to a day of a plan, and return the plan with the meal's ID in addedId.",
		Args:    []Param{planID},
		Options: []Param{
			oneDay,
			{Name: "meal-type", Kind: Positive, Required: true, Help: "The meal type's ID, from meal-types list"},
			{Name: "recipe", Kind: Positive, Help: "The recipe's ID; give this or --placeholder"},
			{Name: "placeholder", Help: "The name of a meal without a recipe"},
			{Name: "servings", Kind: Decimal, Required: true, Help: "Servings, above 0; fractions allowed"},
			requestKeyOption,
		},
		Examples: []string{
			"ziva-cli plans add-meal 3 --day 11 --meal-type 2 --recipe 42 --servings 1.5",
			`ziva-cli plans add-meal current --day 11 --meal-type 3 --placeholder "Eating out" --servings 1`,
		},
		Uses: []Use{
			{addPlanMeal, []string{"id", "dayId", "mealTypeId", "recipeId", "placeholderName", "servings", requestKeyField}},
			currentPlanUse,
		},
		Run: func(ctx context.Context, call *Call) (any, error) {
			if call.Has("recipe") == call.Has("placeholder") {
				return nil, wrongUsage(call.command, "give one of --recipe and --placeholder", "Follow the usage. See `ziva-cli plans add-meal --help`.")
			}
			body := mealFields(call)
			if !call.Has("recipe") {
				body["recipeId"] = nil
			}
			return changePlan(ctx, call, addPlanMeal, body)
		},
	},
	{
		Name:    "plans edit-meal",
		Summary: "Change the given parts of one meal or move it to another day, keep the rest, and return the plan.",
		Args:    []Param{planID},
		Options: []Param{
			oneMeal,
			{Name: "recipe", Kind: Positive, Help: "Another recipe's ID; also takes the place of a placeholder"},
			{Name: "placeholder", Help: "The name of a meal without a recipe; also takes the place of a recipe"},
			{Name: "servings", Kind: Decimal, Help: "Servings, above 0; fractions allowed"},
			{Name: "meal-type", Kind: Positive, Help: "The ID of the meal type to move it to"},
			{Name: "day", Kind: Positive, Help: "The ID of the day of the same plan to move it to"},
		},
		Examples: []string{
			"ziva-cli plans edit-meal 3 --meal 21 --recipe 42",
			"ziva-cli plans edit-meal current --meal 21 --day 12 --meal-type 3",
		},
		Uses: []Use{
			{changePlanMeal, []string{"id", "mealId", "dayId", "mealTypeId", "recipeId", "placeholderName", "servings"}},
			currentPlanUse,
		},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body := mealFields(call)
			if call.Has("day") {
				body["dayId"] = call.Number("day")
			}
			refuse := func(message string) error {
				return wrongUsage(call.command, message, "Follow the usage. See `ziva-cli plans edit-meal --help`.")
			}
			switch {
			case len(body) == 0:
				return nil, refuse("nothing to change: give --recipe, --placeholder, --servings, --meal-type or --day")
			case call.Has("recipe") && call.Has("placeholder"):
				return nil, refuse("--recipe and --placeholder contradict each other")
			}
			return changePlan(ctx, call, changePlanMeal, body)
		},
	},
	{
		Name:     "plans remove-meal",
		Summary:  "Remove one meal from a plan, and return the plan. Needs no --yes.",
		Args:     []Param{planID},
		Options:  []Param{oneMeal},
		Examples: []string{"ziva-cli plans remove-meal 3 --meal 21"},
		Uses:     []Use{{removePlanMeal, []string{"id", "mealId"}}, currentPlanUse},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return changePlan(ctx, call, removePlanMeal, nil)
		},
	},
}

// changePlan sends one of the operations above for the plan the command names,
// and for its --day or --meal when the path has one.
func changePlan(ctx context.Context, call *Call, operation Operation, body any) (any, error) {
	id, err := call.Plan(ctx, "id")
	if err != nil {
		return nil, err
	}
	params := planPath(id)
	for name, option := range map[string]string{"dayId": oneDay.Name, "mealId": oneMeal.Name} {
		if strings.Contains(operation.Path, "{"+name+"}") {
			params[name] = call.Text(option)
		}
	}
	plan, err := call.Send(ctx, operation, params, body)
	if isStatus(err, http.StatusNotFound) {
		// The plan, the day or the meal: Ziva's message says which.
		return nil, planPartNotFound(err.Error(), id)
	}
	return plan, err
}

func planPartNotFound(message string, planID int64) *Error {
	return &Error{
		Code: codeNotFound, Status: http.StatusNotFound, Message: message,
		Fix: fmt.Sprintf("Read the plan with `ziva-cli plans get %d` for the IDs of its days and meals. If there is no such plan, see `ziva-cli plans list`. If the IDs are right, compare the versions with `ziva-cli version`.", planID),
	}
}

func runPlansAddDay(ctx context.Context, call *Call) (any, error) {
	input, err := call.ReadObject()
	if err != nil {
		return nil, err
	}
	body := map[string]any{}
	for field, value := range input {
		if !slices.Contains([]string{"label", "meals"}, field) {
			return nil, call.wrongInput(fmt.Sprintf("a new day has no field %q; the fields are label, meals", field))
		}
		body[field] = value
	}
	if _, given := body["label"]; !given {
		return nil, call.wrongInput("the day needs a label")
	}
	if err := putPlace(call, body); err != nil {
		return nil, err
	}
	return changePlan(ctx, call, addPlanDay, body)
}

// putPlace adds the place that the options of dayPlaces give, if any.
func putPlace(call *Call, body map[string]any) error {
	for _, place := range []string{"top", "bottom", "after"} {
		if !call.Has(place) {
			continue
		}
		if _, given := body["place"]; given {
			return wrongPlace(call)
		}
		body["place"] = place
	}
	if call.Has("after") {
		body["after"] = call.Number("after")
	}
	return nil
}

func wrongPlace(call *Call) *Error {
	return wrongUsage(call.command, "give one of --top, --bottom and --after", fmt.Sprintf("Follow the usage. See `ziva-cli %s --help`.", call.command.Name))
}

// mealFields returns the fields of a meal that the options give.
func mealFields(call *Call) map[string]any {
	fields := map[string]any{}
	if call.Has("meal-type") {
		fields["mealTypeId"] = call.Number("meal-type")
	}
	if call.Has("recipe") {
		fields["recipeId"] = call.Number("recipe")
	}
	if call.Has("placeholder") {
		fields["placeholderName"] = call.Text("placeholder")
	}
	if call.Has("servings") {
		fields["servings"] = call.Decimal("servings")
	}
	return fields
}

// readPlanDayRemoval reads what goes with the day.
func readPlanDayRemoval(ctx context.Context, call *Call) (Deletion, error) {
	id, err := call.Plan(ctx, "id")
	if err != nil {
		return Deletion{}, err
	}
	data, err := call.Send(ctx, getPlan, planPath(id), nil)
	if err != nil {
		return Deletion{}, err
	}
	var plan struct {
		Days []struct {
			ID    int64
			Label string
			Meals []struct{}
		}
	}
	if err := json.Unmarshal(data, &plan); err != nil {
		return Deletion{}, fmt.Errorf("reading the plan of the day to remove: %w", err)
	}
	for _, day := range plan.Days {
		if day.ID != call.Number(oneDay.Name) {
			continue
		}
		removal := Deletion{Record: map[string]any{"type": "plan-day", "id": day.ID, "name": day.Label, "planId": id}}
		if len(day.Meals) == 0 {
			removal.Unconfirmed = true
		} else {
			removal.Effects = map[string]any{"meals": len(day.Meals)}
		}
		return removal, nil
	}
	return Deletion{}, planPartNotFound(fmt.Sprintf("this plan has no day %d", call.Number(oneDay.Name)), id)
}
