package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

// Grocery lists have keys of their own (ADR 0006), which ownKey declares. Ziva
// keeps them for as long as their list and doesn't compare what comes with them.
var (
	listGroceryLists  = Operation{"list-grocery-lists", "GET", "/grocery-lists"}
	getGroceryList    = Operation{"get-grocery-list", "GET", "/grocery-lists/{id}"}
	createGroceryList = ownKey(keyInBody, Operation{"create-grocery-list", "POST", "/grocery-lists"})
	renameGroceryList = ownKey(keyInBody, Operation{"rename-grocery-list", "PATCH", "/grocery-lists/{id}"})
	deleteGroceryList = ownKey(keyInQuery, Operation{"delete-grocery-list", "DELETE", "/grocery-lists/{id}"})

	previewGroceryItems = Operation{"preview-grocery-items", "POST", "/grocery-lists/{id}/items/preview"}
	addGroceryItems     = ownKey(keyInBody, Operation{"add-grocery-items", "POST", "/grocery-lists/{id}/items"})
	addPlanToList       = ownKey(keyInBody, Operation{"add-plan-to-grocery-list", "POST", "/grocery-lists/{id}/plans"})
	addRecipeToList     = ownKey(keyInBody, Operation{"add-recipe-to-grocery-list", "POST", "/grocery-lists/{id}/recipes"})
	changeGroceryItem   = ownKey(keyInBody, Operation{"change-grocery-item", "POST", "/grocery-lists/{id}/item-changes"})
	// Checks take no key, so a lost answer is never repeated.
	setGroceryChecks = Operation{"set-grocery-checks", "PUT", "/grocery-lists/{id}/checks"}

	moveGroceryItems   = ownKey(keyInBody, Operation{"move-grocery-items", "POST", "/grocery-lists/{id}/moves"})
	removeGroceryItem  = ownKey(keyInQuery, Operation{"remove-grocery-item", "DELETE", "/grocery-lists/{id}/items/{itemId}"})
	undoGroceryRemoval = ownKey(keyInBody, Operation{"undo-grocery-removal", "POST", "/grocery-lists/{id}/undo"})
)

// groceryKeyOption is requestKeyOption for the grocery lists' keys.
func groceryKeyOption(help string) Param {
	return Param{Name: requestKeyOption.Name, Help: "Only to repeat a command that failed with outcome_unknown: the key from its details. " + help}
}

const sameChangeOnce = "The list takes the change once per key, and ignores the input of a repeat"

// addOnce goes for the adds by ID, which Ziva itself takes once per key.
const addOnce = "The list takes the add once per key; without one, each run adds the amounts again"

const itemsInput = "Fields:\n" +
	"  text  one item per line, such as \"2l milk\", the unit against its amount;\n" +
	"        Ziva removes list markers"

var (
	listID  = Param{Name: "id", Kind: Positive, Help: "The grocery list's ID, from groceries list"}
	oneItem = Param{Name: "item", Kind: Positive, Required: true, Help: "The item's ID, from groceries get"}
	items   = Param{Name: "items", Kind: PositiveList, Required: true, Help: "IDs of items, from groceries get"}
)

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
			{Name: "plan", Kind: PlanID, Help: "The ID, from plans list, of a plan whose groceries the list starts with, or current"},
			groceryKeyOption("A key makes one list and returns it, also with other input. It makes a new one if the list was deleted since"),
		},
		Examples: []string{
			`ziva-cli groceries create --name "Saturday shop"`,
			"ziva-cli groceries create --plan 3",
		},
		Uses: []Use{currentPlanUse, {createGroceryList, []string{"name", "planId", ownKeyField}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body := map[string]any{}
			if call.Has("name") {
				body["name"] = call.Text("name")
			}
			if call.Has("plan") {
				planID, err := call.Plan(ctx, "plan")
				if err != nil {
					return nil, err
				}
				body["planId"] = planID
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
	{
		Name:    "groceries preview-items",
		Summary: "Show the items Ziva reads from text, with warnings. Saves nothing.",
		Args:    []Param{listID},
		Input:   itemsInput,
		Examples: []string{
			`printf '%s' '{"text":"2l milk\nbread"}' | ziva-cli groceries preview-items 7`,
		},
		Uses: []Use{{previewGroceryItems, []string{"id", "text"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body, err := readItemsText(call)
			if err != nil {
				return nil, err
			}
			return call.Read(ctx, previewGroceryItems, map[string]string{"id": call.Text("id")}, body)
		},
	},
	{
		Name:    "groceries add-items",
		Summary: "Add items written as text to the top of a list, and return the list.",
		Args:    []Param{listID},
		Input:   itemsInput,
		Options: []Param{groceryKeyOption("The list takes the add once per key")},
		Examples: []string{
			`printf '%s' '{"text":"2l milk\nbread"}' | ziva-cli groceries add-items 7`,
		},
		Uses: []Use{{getGroceryList, []string{"id"}}, {addGroceryItems, []string{"id", "text", ownKeyField}}},
		Run:  runGroceriesAddItems,
	},
	{
		Name:    "groceries add-plan",
		Summary: "Add what a plan takes to buy to the bottom of a list, and return the list.",
		Args:    []Param{listID},
		Options: []Param{
			{Name: "plan", Kind: PlanID, Required: true, Help: "The plan's ID from plans list, or current"},
			groceryKeyOption(addOnce),
		},
		Examples: []string{
			"ziva-cli groceries add-plan 7 --plan 3",
			"ziva-cli groceries add-plan 7 --plan current",
		},
		Uses: []Use{currentPlanUse, {addPlanToList, []string{"id", "planId", ownKeyField}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			planID, err := call.Plan(ctx, "plan")
			if err != nil {
				return nil, err
			}
			return groceryListResult(call.Send(ctx, addPlanToList, map[string]string{"id": call.Text("id")}, map[string]any{"planId": planID}))
		},
	},
	{
		Name:    "groceries add-recipe",
		Summary: "Add a recipe's ingredients, scaled to the servings, to the bottom of a list, and return the list.",
		Args:    []Param{listID},
		Options: []Param{
			{Name: "recipe", Kind: Positive, Required: true, Help: "The recipe's ID, from recipes list"},
			{Name: "servings", Kind: Decimal, Required: true, Help: "Servings to buy for, above 0; fractions allowed"},
			groceryKeyOption(addOnce),
		},
		Examples: []string{"ziva-cli groceries add-recipe 7 --recipe 42 --servings 2.5"},
		Uses:     []Use{{addRecipeToList, []string{"id", "recipeId", "servings", ownKeyField}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body := map[string]any{"recipeId": call.Number("recipe"), "servings": call.Decimal("servings")}
			return groceryListResult(call.Send(ctx, addRecipeToList, map[string]string{"id": call.Text("id")}, body))
		},
	},
	{
		Name:    "groceries edit-item",
		Summary: "Change the given parts of an item, keep the others, and return the list.",
		Args:    []Param{listID},
		Options: []Param{
			oneItem,
			{Name: "name", Help: "The new name"},
			{Name: "amount", Kind: Decimal, Help: "The new amount; an item's recipe shares scale with it"},
			{Name: "unit", Help: "The new unit; --unit= removes it"},
			{Name: "no-amount", Kind: Switch, Help: "Remove the amount; an item from a recipe needs one"},
			{Name: "text", Help: "Rewrite the whole item, read as add-items reads a line; not with the options above"},
			groceryKeyOption(sameChangeOnce),
		},
		Examples: []string{
			"ziva-cli groceries edit-item 7 --item 31 --amount 1.5",
			`ziva-cli groceries edit-item 7 --item 31 --text "3l oat milk"`,
		},
		Uses: []Use{
			{getGroceryList, []string{"id"}},
			{changeGroceryItem, []string{"id", "itemId", "name", "amount", "unit", "clearAmount", "text", ownKeyField}},
		},
		Run: runGroceriesEditItem,
	},
	{
		Name:     "groceries check",
		Summary:  "Check items off, and return the list.",
		Args:     []Param{listID},
		Options:  []Param{items},
		Examples: []string{"ziva-cli groceries check 7 --items 31,32"},
		Uses:     []Use{{getGroceryList, []string{"id"}}, {setGroceryChecks, []string{"id", "checks.id", "checks.checked"}}},
		Run:      runGroceriesCheck(true),
	},
	{
		Name:     "groceries uncheck",
		Summary:  "Put checked items back among those to buy, and return the list.",
		Args:     []Param{listID},
		Options:  []Param{items},
		Examples: []string{"ziva-cli groceries uncheck 7 --items 31"},
		Uses:     []Use{{getGroceryList, []string{"id"}}, {setGroceryChecks, []string{"id", "checks.id", "checks.checked"}}},
		Run:      runGroceriesCheck(false),
	},
	{
		Name:    "groceries move-items",
		Summary: "Move items to the top, the bottom or after an item, and return the list.",
		Args:    []Param{listID},
		Options: []Param{
			{Name: "items", Kind: PositiveList, Required: true, Help: "IDs of the items to move, in the order they land"},
			{Name: "top", Kind: Switch, Help: "To the top"},
			{Name: "bottom", Kind: Switch, Help: "To the bottom"},
			{Name: "after", Kind: Positive, Help: "Right after the item with this ID"},
			groceryKeyOption(sameChangeOnce),
		},
		Examples: []string{
			"ziva-cli groceries move-items 7 --items 31,32 --top",
			"ziva-cli groceries move-items 7 --items 31 --after 40",
		},
		Uses: []Use{{getGroceryList, []string{"id"}}, {moveGroceryItems, []string{"id", "ids", "place", "after", ownKeyField}}},
		Run:  runGroceriesMoveItems,
	},
	{
		Name:     "groceries remove-item",
		Summary:  "Remove an item; return the list and the token that undoes it. Needs no --yes.",
		Args:     []Param{listID},
		Options:  []Param{oneItem, groceryKeyOption("The list takes the removal once per key, and returns the token of the first one")},
		Examples: []string{"ziva-cli groceries remove-item 7 --item 31"},
		Uses:     []Use{{getGroceryList, []string{"id"}}, {removeGroceryItem, []string{"id", "itemId", ownKeyField}}},
		Run:      runGroceriesRemoveItem,
	},
	{
		Name:    "groceries undo-removal",
		Summary: "Put back a removed item, within 10 minutes of removing it, and return the list.",
		Args:    []Param{listID},
		Options: []Param{{Name: "token", Required: true, Help: "The undoToken that remove-item returned"}, groceryKeyOption(sameChangeOnce)},
		Examples: []string{
			"ziva-cli groceries undo-removal 7 --token 4f9a1c0b7d2e8a63",
		},
		Uses: []Use{{undoGroceryRemoval, []string{"id", "token", ownKeyField}}},
		Run:  runGroceriesUndoRemoval,
	},
}

func runGroceriesMoveItems(ctx context.Context, call *Call) (any, error) {
	places := []string{}
	for _, place := range []string{"top", "bottom", "after"} {
		if call.Has(place) {
			places = append(places, place)
		}
	}
	if len(places) != 1 {
		return nil, wrongUsage(call.command, "give one of --top, --bottom and --after", "Follow the usage. See `ziva-cli groceries move-items --help`.")
	}

	// Ziva skips the items it doesn't know, so look first.
	list, err := readGroceryList(ctx, call)
	if err != nil {
		return nil, err
	}
	if list.has(call) {
		return groceryListResult(list.document, nil)
	}
	ids := call.Numbers("items")
	body := map[string]any{"ids": ids, "place": places[0]}
	needed := ids
	if call.Has("after") {
		body["after"] = call.Number("after")
		needed = append(slices.Clone(ids), call.Number("after"))
	}
	if err := list.require(call, needed...); err != nil {
		return nil, err
	}
	return groceryListResult(call.Send(ctx, moveGroceryItems, map[string]string{"id": call.Text("id")}, body))
}

func runGroceriesRemoveItem(ctx context.Context, call *Call) (any, error) {
	list, err := readGroceryList(ctx, call)
	if err != nil {
		return nil, err
	}
	// A removal the list already has is sent again, for its undo token.
	if !list.has(call) {
		if err := list.require(call, call.Number("item")); err != nil {
			return nil, err
		}
	}
	data, err := call.Send(ctx, removeGroceryItem, map[string]string{"id": call.Text("id"), "itemId": call.Text("item")}, nil)
	if err != nil {
		return nil, err
	}
	var removal struct {
		List      json.RawMessage `json:"list"`
		UndoToken string          `json:"undoToken"`
	}
	if err := json.Unmarshal(data, &removal); err != nil {
		return nil, fmt.Errorf("reading the removal: %w", err)
	}
	remaining, err := groceryListResult(removal.List, nil)
	if err != nil {
		return nil, err
	}
	return map[string]any{"list": remaining, "undoToken": removal.UndoToken}, nil
}

func runGroceriesUndoRemoval(ctx context.Context, call *Call) (any, error) {
	list, err := call.Send(ctx, undoGroceryRemoval, map[string]string{"id": call.Text("id")}, map[string]any{"token": call.Text("token")})
	// Ziva's 422 without refused fields: it no longer keeps this removal.
	var response *zivaapi.ResponseError
	if errors.As(err, &response) && isStatus(err, http.StatusUnprocessableEntity) && response.Errors == nil {
		return nil, &Error{
			Code: codeRefused, Status: response.StatusCode, Message: response.Message,
			Fix: "Ziva keeps a removal for 10 minutes and until it restarts, and undoes it once. Read the list, and if the item is still missing, ask the owner whether to add it again with `ziva-cli groceries add-items`.",
		}
	}
	return groceryListResult(list, err)
}

// readItemsText reads the input of the commands that take items as text.
func readItemsText(call *Call) (map[string]any, error) {
	input, err := call.ReadObject()
	if err != nil {
		return nil, err
	}
	var text string
	if len(input) != 1 || json.Unmarshal(input["text"], &text) != nil {
		return nil, call.wrongInput("the input must have one field, text, with the items as text")
	}
	return map[string]any{"text": text}, nil
}

func runGroceriesAddItems(ctx context.Context, call *Call) (any, error) {
	body, err := readItemsText(call)
	if err != nil {
		return nil, err
	}
	// Ziva takes a repeated add as the device's: it sets the added items' checks
	// again, and would uncheck what was checked since. So an add that the list
	// already has isn't sent.
	if call.Has(requestKeyOption.Name) {
		list, err := readGroceryList(ctx, call)
		if err != nil {
			return nil, err
		}
		if list.has(call) {
			return groceryListResult(list.document, nil)
		}
	}
	return groceryListResult(call.Send(ctx, addGroceryItems, map[string]string{"id": call.Text("id")}, body))
}

func runGroceriesEditItem(ctx context.Context, call *Call) (any, error) {
	body := map[string]any{"itemId": call.Number("item")}
	for _, name := range []string{"text", "name", "unit"} {
		if call.Has(name) {
			body[name] = call.Text(name)
		}
	}
	if call.Has("amount") {
		body["amount"] = call.Decimal("amount")
	}
	if call.Has("no-amount") {
		body["clearAmount"] = true
	}
	refuse := func(message string) error {
		return wrongUsage(call.command, message, "Follow the usage. See `ziva-cli groceries edit-item --help`.")
	}
	switch {
	case len(body) == 1:
		return nil, refuse("nothing to change: give --name, --amount, --unit, --no-amount or --text")
	case call.Has("text") && len(body) > 2:
		return nil, refuse("--text rewrites the whole item, so it takes no other change")
	case call.Has("amount") && call.Has("no-amount"):
		return nil, refuse("--amount and --no-amount contradict each other")
	}

	// Ziva skips a change of an item that isn't there, so look first.
	list, err := readGroceryList(ctx, call)
	if err != nil {
		return nil, err
	}
	if list.has(call) {
		return groceryListResult(list.document, nil)
	}
	if err := list.require(call, call.Number("item")); err != nil {
		return nil, err
	}
	return groceryListResult(call.Send(ctx, changeGroceryItem, map[string]string{"id": call.Text("id")}, body))
}

func runGroceriesCheck(checked bool) func(context.Context, *Call) (any, error) {
	return func(ctx context.Context, call *Call) (any, error) {
		list, err := readGroceryList(ctx, call)
		if err != nil {
			return nil, err
		}
		// Ziva skips the items it doesn't know, so refuse them all together.
		ids := call.Numbers("items")
		if err := list.require(call, ids...); err != nil {
			return nil, err
		}
		checks := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			checks = append(checks, map[string]any{"id": id, "checked": checked})
		}
		return groceryListResult(call.Send(ctx, setGroceryChecks, map[string]string{"id": call.Text("id")}, map[string]any{"checks": checks}))
	}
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
	record := map[string]any{"type": "grocery-list", "id": call.Number("id")}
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
	document    json.RawMessage
}

// has reports whether the list already took the change of the given key.
func (l savedList) has(call *Call) bool {
	return call.Has(requestKeyOption.Name) && slices.Contains(l.AppliedKeys, call.Text(requestKeyOption.Name))
}

// require fails for the first ID that is no item of the list.
func (l savedList) require(call *Call, ids ...int64) error {
	for _, id := range ids {
		found := false
		for _, item := range l.Items {
			found = found || item.ID == id
		}
		if !found {
			return &Error{
				Code: codeNotFound, Details: map[string]any{"listId": call.Number("id"), "itemId": id},
				Message: fmt.Sprintf("grocery list %d has no item %d; nothing was changed", call.Number("id"), id),
				Fix:     fmt.Sprintf("Read the list with `ziva-cli groceries get %d`. Items with the same name and unit are one item, under the oldest ID.", call.Number("id")),
			}
		}
	}
	return nil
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
	list.document = data
	return list, nil
}
