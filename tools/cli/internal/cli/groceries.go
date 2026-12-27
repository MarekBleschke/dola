package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// Grocery lists have keys of their own (ADR 0006), which ownKey declares. Ziva
// keeps them for as long as their list and doesn't compare what comes with them.
var (
	listGroceryLists  = Operation{"list-grocery-lists", "GET", "/grocery-lists"}
	getGroceryList    = Operation{"get-grocery-list", "GET", "/grocery-lists/{id}"}
	createGroceryList = ownKey(keyInBody, Operation{"create-grocery-list", "POST", "/grocery-lists"})
	renameGroceryList = ownKey(keyInBody, Operation{"rename-grocery-list", "PATCH", "/grocery-lists/{id}"})
	deleteGroceryList = ownKey(keyInQuery, Operation{"delete-grocery-list", "DELETE", "/grocery-lists/{id}"})
)

// groceryKeyOption is requestKeyOption for the grocery lists' keys.
func groceryKeyOption(help string) Param {
	return Param{Name: requestKeyOption.Name, Help: "Only to repeat a command that failed with outcome_unknown: the key from its details. " + help}
}

const sameChangeOnce = "The list takes the change once per key, and ignores the input of a repeat"

var listID = Param{Name: "id", Kind: Positive, Help: "The grocery list's ID"}

var groceryCommands = []Command{
	{
		Name:     "groceries list",
		Summary:  "List the grocery lists, newest first, with how much is left to buy.",
		Examples: []string{"ziva-cli groceries list"},
		Uses:     []Use{{listGroceryLists, nil}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			data, err := call.Send(ctx, listGroceryLists, nil, nil)
			if err != nil {
				return nil, err
			}
			var rows []map[string]json.RawMessage
			if err := json.Unmarshal(data, &rows); err != nil {
				return nil, fmt.Errorf("reading the grocery lists: %w", err)
			}
			for _, row := range rows {
				delete(row, ownKeyField)
			}
			return rows, nil
		},
	},
	{
		Name:     "groceries get",
		Summary:  "Read one grocery list with its items.",
		Args:     []Param{listID},
		Examples: []string{"ziva-cli groceries get 7"},
		Uses:     []Use{{getGroceryList, []string{"id"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return groceryListResult(call.Send(ctx, getGroceryList, map[string]string{"id": call.Text("id")}, nil))
		},
	},
	{
		Name:    "groceries create",
		Summary: "Make a new grocery list, empty or with a plan's groceries, and return it.",
		Options: []Param{
			{Name: "name", Help: "The list's name; else the plan's name, or \"Groceries\""},
			{Name: "plan", Kind: Positive, Help: "The ID of a plan whose groceries the list starts with"},
			groceryKeyOption("A key makes one list and returns it, also with other input. It makes a new one if the list was deleted since"),
		},
		Examples: []string{
			`ziva-cli groceries create --name "Saturday shop"`,
			"ziva-cli groceries create --plan 3",
		},
		Uses: []Use{{createGroceryList, []string{"name", "planId", ownKeyField}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body := map[string]any{}
			if call.Has("name") {
				body["name"] = call.Text("name")
			}
			if call.Has("plan") {
				body["planId"] = call.Number("plan")
			}
			return groceryListResult(call.Send(ctx, createGroceryList, nil, body))
		},
	},
	{
		Name:     "groceries rename",
		Summary:  "Rename a grocery list and return it.",
		Args:     []Param{listID},
		Options:  []Param{{Name: "name", Required: true, Help: "The new name"}, groceryKeyOption(sameChangeOnce)},
		Examples: []string{`ziva-cli groceries rename 7 --name "Market shop"`},
		Uses:     []Use{{renameGroceryList, []string{"id", "name", ownKeyField}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return groceryListResult(call.Send(ctx, renameGroceryList, map[string]string{"id": call.Text("id")}, map[string]any{"name": call.Text("name")}))
		},
	},
	{
		Name:    "groceries delete",
		Summary: "Delete a grocery list with all its items. Needs --yes.",
		Args:    []Param{listID},
		Options: withDeleteOptions(groceryKeyOption("A list is never deleted twice")),
		Examples: []string{
			"ziva-cli groceries delete 7 --dry-run",
			"ziva-cli groceries delete 7 --yes",
		},
		Uses: []Use{{getGroceryList, []string{"id"}}, {deleteGroceryList, []string{"id", ownKeyField}}},
		Run: runDelete(readGroceryListDeletion, func(ctx context.Context, call *Call) error {
			_, err := call.Send(ctx, deleteGroceryList, map[string]string{"id": call.Text("id")}, nil)
			return err
		}),
	},
}

// groceryListResult is a list as the commands print it: without the keys that
// only a device's offline changes need.
func groceryListResult(data json.RawMessage, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	var list map[string]json.RawMessage
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("reading the grocery list: %w", err)
	}
	if err := json.Unmarshal(list["items"], &items); err != nil {
		return nil, fmt.Errorf("reading the grocery list's items: %w", err)
	}
	for _, item := range items {
		delete(item, "addKeys")
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	list["items"] = encoded
	delete(list, ownKeyField)
	delete(list, "appliedKeys")
	return list, nil
}

// readGroceryListDeletion reads what goes with a list: its items.
func readGroceryListDeletion(ctx context.Context, call *Call) (Deletion, error) {
	record := map[string]any{"type": "grocery_list", "id": call.Number("id")}
	list, err := readGroceryList(ctx, call)
	// Repeated under its key, a delete that already happened still succeeds.
	if isStatus(err, http.StatusNotFound) && call.Has(requestKeyOption.Name) && !call.Has(dryRunOption) {
		return Deletion{Record: record}, nil
	}
	if err != nil {
		return Deletion{}, err
	}
	record["name"] = list.Name
	toBuy := 0
	for _, item := range list.Items {
		if !item.Checked {
			toBuy++
		}
	}
	return Deletion{Record: record, Effects: map[string]any{"items": len(list.Items), "itemsToBuy": toBuy}}, nil
}

// savedList is what the commands read from a list before they change it.
type savedList struct {
	Name  string
	Items []struct {
		ID      int64
		Checked bool
	}
	AppliedKeys []string `json:"appliedKeys"`
}

// readGroceryList reads the list the command names.
func readGroceryList(ctx context.Context, call *Call) (savedList, error) {
	var list savedList
	data, err := call.Send(ctx, getGroceryList, map[string]string{"id": call.Text("id")}, nil)
	if err != nil {
		return list, err
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return list, fmt.Errorf("reading the grocery list: %w", err)
	}
	return list, nil
}
