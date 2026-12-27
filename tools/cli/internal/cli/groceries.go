package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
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
	changeGroceryItem   = ownKey(keyInBody, Operation{"change-grocery-item", "POST", "/grocery-lists/{id}/item-changes"})
	// Checks take no key, so a lost answer is never repeated.
	setGroceryChecks = Operation{"set-grocery-checks", "PUT", "/grocery-lists/{id}/checks"}
)

// groceryKeyOption is requestKeyOption for the grocery lists' keys.
func groceryKeyOption(help string) Param {
	return Param{Name: requestKeyOption.Name, Help: "Only to repeat a command that failed with outcome_unknown: the key from its details. " + help}
}

const sameChangeOnce = "The list takes the change once per key, and ignores the input of a repeat"

const itemsInput = "Fields:\n" +
	"  text  one item per line, such as \"2l milk\", the unit against its amount;\n" +
	"        Ziva removes list markers"

var (
	listID  = Param{Name: "id", Kind: Positive, Help: "The grocery list's ID"}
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
			return call.Send(ctx, previewGroceryItems, map[string]string{"id": call.Text("id")}, body)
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
