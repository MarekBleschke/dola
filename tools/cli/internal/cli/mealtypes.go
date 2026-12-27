package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

var (
	listMealTypes    = Operation{"list-meal-types", "GET", "/meal-types"}
	addMealType      = Operation{"add-meal-type", "POST", "/meal-types"}
	renameMealType   = Operation{"rename-meal-type", "PATCH", "/meal-types/{id}"}
	reorderMealTypes = Operation{"reorder-meal-types", "PUT", "/meal-types/order"}
	deleteMealType   = Operation{"delete-meal-type", "DELETE", "/meal-types/{id}"}
)

var mealTypeID = Param{Name: "id", Kind: Positive, Help: "The meal type's ID, from `ziva-cli meal-types list`"}

const reassignOption = "reassign-to"

var mealTypeCommands = []Command{
	{
		Name:     "meal-types list",
		Summary:  "List the meal types in order, each with how many plan meals and intake entries use it.",
		Examples: []string{"ziva-cli meal-types list"},
		Uses:     []Use{{Operation: listMealTypes}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, listMealTypes, nil, nil)
		},
	},
	{
		Name:     "meal-types add",
		Summary:  "Add a meal type to the end of the list and return it with its ID.",
		Options:  []Param{{Name: "name", Required: true, Help: "A name no other meal type has, ignoring case"}},
		Examples: []string{`ziva-cli meal-types add --name "Second breakfast"`},
		Uses:     []Use{{addMealType, []string{"name"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, addMealType, nil, map[string]string{"name": call.Text("name")})
		},
	},
	{
		Name:     "meal-types rename",
		Summary:  "Rename a meal type everywhere.",
		Args:     []Param{mealTypeID},
		Options:  []Param{{Name: "name", Required: true, Help: "A name no other meal type has, ignoring case"}},
		Examples: []string{"ziva-cli meal-types rename 4 --name Supper"},
		Uses:     []Use{{renameMealType, []string{"id", "name"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, renameMealType, map[string]string{"id": call.Text("id")}, map[string]string{"name": call.Text("name")})
		},
	},
	{
		Name:     "meal-types reorder",
		Summary:  "Put the meal types in a new order, which orders meals everywhere, and return the list.",
		Options:  []Param{{Name: "ids", Kind: PositiveList, Required: true, Help: "Every meal type's ID exactly once, in the new order"}},
		Examples: []string{"ziva-cli meal-types reorder --ids 1,3,2,4"},
		Uses:     []Use{{reorderMealTypes, []string{"ids"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, reorderMealTypes, nil, map[string][]int64{"ids": call.Numbers("ids")})
		},
	},
	{
		Name:    "meal-types delete",
		Summary: "Delete a meal type, moving its meals to another. Needs --yes.",
		Args:    []Param{mealTypeID},
		Options: withDeleteOptions(Param{
			Name: reassignOption, Kind: Positive,
			Help: "The meal type its meals move to; needed when it has any, except with --dry-run",
		}),
		Examples: []string{
			"ziva-cli meal-types delete 4 --dry-run",
			"ziva-cli meal-types delete 4 --reassign-to 2 --yes",
		},
		Uses: []Use{{Operation: listMealTypes}, {deleteMealType, []string{"id", "reassignTo"}}},
		Run: runDelete(readMealTypeDeletion, func(ctx context.Context, call *Call) error {
			params := map[string]string{"id": call.Text("id")}
			if call.Has(reassignOption) {
				params["reassignTo"] = call.Text(reassignOption)
			}
			_, err := call.Send(ctx, deleteMealType, params, nil)
			return err
		}),
	},
}

type mealTypeRow struct {
	ID        int64
	Name      string
	MealCount int
}

// readMealTypeDeletion reads what deleting the meal type moves. It refuses what
// Ziva would, so that a preview doesn't promise a deletion that can't happen.
func readMealTypeDeletion(ctx context.Context, call *Call) (Deletion, error) {
	id, target := call.Number("id"), call.Number(reassignOption)
	if id == target {
		return Deletion{}, wrongUsage(call.command, "--"+reassignOption+" names the meal type being deleted",
			"Name another meal type from `ziva-cli meal-types list`.")
	}
	data, err := call.Send(ctx, listMealTypes, nil, nil)
	if err != nil {
		return Deletion{}, err
	}
	var list []mealTypeRow
	if err := json.Unmarshal(data, &list); err != nil {
		return Deletion{}, fmt.Errorf("reading the meal types: %w", err)
	}
	find := func(id int64) (mealTypeRow, error) {
		at := slices.IndexFunc(list, func(row mealTypeRow) bool { return row.ID == id })
		if at < 0 {
			return mealTypeRow{}, notFound("meal type", id)
		}
		return list[at], nil
	}
	mealType, err := find(id)
	if err != nil {
		return Deletion{}, err
	}
	if len(list) == 1 {
		return Deletion{}, &Error{
			Code: codeConflict, Message: "the last meal type can't be deleted",
			Fix: "Add another meal type first, or rename this one.",
		}
	}
	var reassign any
	if call.Has(reassignOption) {
		to, err := find(target)
		if err != nil {
			return Deletion{}, err
		}
		reassign = map[string]any{"id": to.ID, "name": to.Name}
	}
	deletion := Deletion{Record: map[string]any{"type": "meal-type", "id": id, "name": mealType.Name}}
	if mealType.MealCount == 0 {
		return deletion, nil
	}
	if reassign == nil && !call.Has(dryRunOption) {
		return Deletion{}, wrongUsage(call.command,
			fmt.Sprintf("--%s is required: %d meals use this meal type; nothing was changed", reassignOption, mealType.MealCount),
			fmt.Sprintf("Ask the owner which meal type from `ziva-cli meal-types list` the meals go to, then add --%s with its ID.", reassignOption))
	}
	deletion.Effects = map[string]any{"movedMeals": mealType.MealCount, "reassignTo": reassign}
	return deletion, nil
}
