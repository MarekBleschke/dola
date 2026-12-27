package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

var (
	listPlans      = Operation{"list-plans", "GET", "/plans"}
	getPlan        = Operation{"get-plan", "GET", "/plans/{id}"}
	getPlanView    = Operation{"get-plan-view", "GET", "/plans/{id}/view"}
	createPlan     = Operation{"create-plan", "POST", "/plans"}
	savePlan       = Operation{"save-plan", "PUT", "/plans/{id}"}
	duplicatePlan  = Operation{"duplicate-plan", "POST", "/plans/{id}/duplicate"}
	deletePlan     = Operation{"delete-plan", "DELETE", "/plans/{id}"}
	setCurrentPlan = Operation{"set-current-plan", "PUT", "/current-plan"}
)

// planFields are the writable fields of a plan, as JSON input names them.
var planFields = []string{"name", "days", "cookOrder"}

// planBody is planFields as the API's innermost fields.
var planBody = []string{
	"name", "cookOrder", "days.id", "days.label",
	"days.meals.id", "days.meals.mealTypeId", "days.meals.recipeId",
	"days.meals.placeholderName", "days.meals.servings",
}

const planInput = `Fields:
  name       text
  days       list of days in order: label and meals, both required, and the id
             of a day you keep
    meals    mealTypeId (from meal-types list), servings above 0, recipeId, and
             the id of a meal you keep. recipeId is null for a meal without a
             recipe, which has a placeholderName instead
  cookOrder  list of recipe IDs, in the order of the prep guide; recipes left
             out of it come after, A-Z

A given days replaces every day of the plan. Send back the id of each day and
meal you keep, on whichever day it is now: one without an id is new, and one left
out is deleted. null is refused for name, days and cookOrder: [] empties a list.`

var planID = Param{Name: "id", Kind: PlanID, Help: "The plan's ID from plans list, or current"}

const onlyOption = "only"

var planParts = []string{"summary", "groceries", "guide", "warnings"}

var planCommands = []Command{
	{
		Name:     "plans list",
		Summary:  "List the plans, most recently changed first, with their counts and which one is current.",
		Examples: []string{"ziva-cli plans list"},
		Uses:     []Use{{listPlans, nil}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, listPlans, nil, nil)
		},
	},
	{
		Name:     "plans get",
		Summary:  "Read a whole plan: its days, meals and cook order, with the IDs and the revision that an edit needs.",
		Args:     []Param{planID},
		Examples: []string{"ziva-cli plans get current", "ziva-cli plans get 3"},
		Uses:     []Use{{getPlan, []string{"id"}}, currentPlanUse},
		Run: func(ctx context.Context, call *Call) (any, error) {
			id, err := call.Plan(ctx, "id")
			if err != nil {
				return nil, err
			}
			return call.Send(ctx, getPlan, planPath(id), nil)
		},
	},
	{
		Name:     "plans view",
		Summary:  "Read what a plan yields: macros, groceries, prep guide and warnings.",
		Args:     []Param{planID},
		Options:  []Param{{Name: onlyOption, Choices: planParts, Help: "Return only this part, beside plan, which says which plan it is"}},
		Examples: []string{"ziva-cli plans view current --only summary", "ziva-cli plans view 3 --only warnings", "ziva-cli plans view 3"},
		Uses:     []Use{{getPlanView, []string{"id"}}, currentPlanUse},
		Run:      runPlansView,
	},
	{
		Name:     "plans create",
		Summary:  "Make an empty plan and return it with its ID. Fill it with plans edit.",
		Options:  []Param{{Name: "name", Required: true, Help: "The plan's name"}, requestKeyOption},
		Examples: []string{`ziva-cli plans create --name "Sample week"`},
		Uses:     []Use{{createPlan, []string{"name", requestKeyField}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, createPlan, nil, map[string]string{"name": call.Text("name")})
		},
	},
	{
		Name:     "plans rename",
		Summary:  "Rename a plan, keeping its days and cook order.",
		Args:     []Param{planID},
		Options:  []Param{{Name: "name", Required: true, Help: "The new name"}},
		Examples: []string{`ziva-cli plans rename 3 --name "Autumn week"`},
		Uses: []Use{
			{getPlan, []string{"id"}},
			{savePlan, append([]string{"id", "revision"}, planBody...)},
			currentPlanUse,
		},
		Run: runPlansRename,
	},
	{
		Name:    "plans edit",
		Summary: "Change the given fields of a plan in one save, keep the others, and return the saved plan.",
		Args: []Param{{Name: planID.Name, Kind: planID.Kind,
			Help: "The plan's ID from plans list, or current. Better the ID that plans get returned with the revision: another plan may be current by now, and at the same revision"}},
		Options: []Param{revisionOption},
		Input:   "Only the fields to change.\n" + planInput,
		Examples: []string{
			"ziva-cli plans edit 3 --revision 4 < changes.json",
			`printf '%s' '{"cookOrder":[12,7]}' | ziva-cli plans edit 3 --revision 4`,
			`printf '%s' '{"days":[{"label":"Mon","meals":[{"mealTypeId":1,"recipeId":12,"servings":2}]}]}' | ziva-cli plans edit 5 --revision 1`,
		},
		Uses: []Use{
			{getPlan, []string{"id"}},
			{savePlan, append([]string{"id", "revision"}, planBody...)},
			currentPlanUse,
		},
		Run: runEdit(edit{
			record: "plan", get: getPlan, save: savePlan,
			fields: planFields, forSave: planForSave,
			empties: map[string]string{"days": "[]", "cookOrder": "[]"},
		}),
	},
	{
		Name:    "plans duplicate",
		Summary: "Copy a plan's days, meals and cook order into a new plan that isn't current, and return the copy.",
		Args:    []Param{planID},
		Options: []Param{{Name: "name", Help: `The copy's name. Default: the plan's name with " (copy)"`}, requestKeyOption},
		Examples: []string{
			`ziva-cli plans duplicate current --name "Next week"`,
			"ziva-cli plans duplicate 3",
		},
		Uses: []Use{{duplicatePlan, []string{"id", "name", requestKeyField}}, currentPlanUse},
		Run: func(ctx context.Context, call *Call) (any, error) {
			id, err := call.Plan(ctx, "id")
			if err != nil {
				return nil, err
			}
			var body any
			if call.Has("name") {
				body = map[string]string{"name": call.Text("name")}
			}
			return call.Send(ctx, duplicatePlan, planPath(id), body)
		},
	},
	{
		Name:    "plans delete",
		Summary: "Delete a plan. Recipes and grocery lists stay. Needs --yes.",
		Args:    []Param{planID},
		Options: withDeleteOptions(),
		Examples: []string{
			"ziva-cli plans delete 3 --dry-run",
			"ziva-cli plans delete 3 --yes",
		},
		Uses: []Use{{getPlan, []string{"id"}}, {deletePlan, []string{"id"}}, currentPlanUse},
		// readPlanDeletion has put the plan's ID in place of current, so the plan
		// that goes is the one it read.
		Run: runDelete(readPlanDeletion, func(ctx context.Context, call *Call) error {
			_, err := call.Send(ctx, deletePlan, map[string]string{"id": call.Text("id")}, nil)
			return err
		}),
	},
	{
		Name:     "plans set-current",
		Summary:  "Make a plan the current one, in place of any other.",
		Args:     []Param{planID},
		Examples: []string{"ziva-cli plans set-current 3"},
		Uses:     []Use{{setCurrentPlan, []string{"planId"}}, currentPlanUse},
		Run: func(ctx context.Context, call *Call) (any, error) {
			id, err := call.Plan(ctx, "id")
			if err != nil {
				return nil, err
			}
			current, err := call.Send(ctx, setCurrentPlan, nil, map[string]any{"planId": id})
			// The plan's ID is all it sends, so that is what Ziva refuses.
			if isStatus(err, http.StatusUnprocessableEntity) {
				return nil, notFound("plan", id)
			}
			return current, err
		},
	},
	{
		Name:     "plans clear-current",
		Summary:  "Leave no plan current. The plans stay as they are.",
		Examples: []string{"ziva-cli plans clear-current"},
		Uses:     []Use{{setCurrentPlan, []string{"planId"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, setCurrentPlan, nil, map[string]any{"planId": nil})
		},
	},
}

func planPath(id int64) map[string]string { return map[string]string{"id": fmt.Sprint(id)} }

func planForSave(plan json.RawMessage) (map[string]json.RawMessage, error) {
	return pickFields(plan, planFields)
}

func runPlansView(ctx context.Context, call *Call) (any, error) {
	id, err := call.Plan(ctx, "id")
	if err != nil {
		return nil, err
	}
	data, err := call.Send(ctx, getPlanView, planPath(id), nil)
	if err != nil || !call.Has(onlyOption) {
		return data, err
	}
	part := call.Text(onlyOption)
	view, err := pickFields(data, []string{"plan", part})
	if err != nil {
		return nil, fmt.Errorf("reading the plan's view: %w", err)
	}
	return view, nil
}

// runPlansRename saves the plan as read with its new name. Ziva refuses the save
// when the plan changed after the read, so a rename needs no revision.
func runPlansRename(ctx context.Context, call *Call) (any, error) {
	id, err := call.Plan(ctx, "id")
	if err != nil {
		return nil, err
	}
	data, err := call.Send(ctx, getPlan, planPath(id), nil)
	if err != nil {
		return nil, err
	}
	document, err := pickFields(data, append([]string{"revision"}, planFields...))
	if err != nil {
		return nil, fmt.Errorf("reading the plan to rename: %w", err)
	}
	if document["name"], err = json.Marshal(call.Text("name")); err != nil {
		return nil, err
	}
	saved, err := call.Send(ctx, savePlan, planPath(id), document)
	if isStatus(err, http.StatusConflict) {
		return nil, &Error{
			Code: codeRevisionConflict, Status: http.StatusConflict, Details: map[string]any{"id": id},
			Message: fmt.Sprintf("plan %d changed while it was being renamed; nothing was saved", id),
			Fix:     "Run the command again.",
		}
	}
	return saved, err
}

// readPlanDeletion reads what deleting the plan takes with it.
func readPlanDeletion(ctx context.Context, call *Call) (Deletion, error) {
	id, err := call.Plan(ctx, "id")
	if err != nil {
		return Deletion{}, err
	}
	data, err := call.Send(ctx, getPlan, planPath(id), nil)
	if err != nil {
		return Deletion{}, err
	}
	var plan struct {
		Name    string
		Current bool
		Days    []struct{ Meals []struct{} }
	}
	if err := json.Unmarshal(data, &plan); err != nil {
		return Deletion{}, fmt.Errorf("reading the plan to delete: %w", err)
	}
	meals := 0
	for _, day := range plan.Days {
		meals += len(day.Meals)
	}
	return Deletion{
		Record:  map[string]any{"type": "plan", "id": id, "name": plan.Name},
		Effects: map[string]any{"days": len(plan.Days), "meals": meals, "leavesNoCurrentPlan": plan.Current},
	}, nil
}
