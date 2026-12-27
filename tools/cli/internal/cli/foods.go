package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

var (
	listFoods         = Operation{"list-foods", "GET", "/foods"}
	getFood           = Operation{"get-food", "GET", "/foods/{id}"}
	createFood        = Operation{"create-food", "POST", "/foods"}
	saveFood          = Operation{"save-food", "PUT", "/foods/{id}"}
	deleteFood        = Operation{"delete-food", "DELETE", "/foods/{id}"}
	searchFoods       = Operation{"search-foods", "GET", "/food-search"}
	findFoodByBarcode = Operation{"find-food-by-barcode", "GET", "/food-barcodes/{code}"}
)

// foodFields are the writable fields of a food, as JSON input names them.
var foodFields = []string{"name", "basis", "macros", "barcode", "portions"}

// foodBody is foodFields as the API's innermost fields.
var foodBody = []string{
	"name", "basis", "barcode",
	"macros.calories", "macros.protein", "macros.carbs", "macros.fat",
	"portions.name", "portions.amount",
}

const foodInput = `Fields:
  name      text
  basis     g or ml: what macros and portions are measured in
  macros    per 100 g or 100 ml: calories, protein, carbs and fat, all four
  barcode   text of 8 to 14 digits, held by one food at most
  portions  list of named measures: name, and amount in g or ml, as basis says`

var foodID = Param{Name: "id", Kind: Positive, Help: "The food's ID, from foods list or foods search"}

var foodCommands = []Command{
	{
		Name:    "foods list",
		Summary: "List or search the owner's foods, but not the Catalog, sorted by name, with their macros.",
		Options: []Param{{Name: "query", Help: "Only foods whose name has words starting with each of these"}},
		Examples: []string{
			`ziva-cli foods list --query "rolled oats"`,
			"ziva-cli foods list",
		},
		Uses: []Use{{listFoods, []string{"q"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			data, err := call.Send(ctx, listFoods, map[string]string{"q": call.Text("query")}, nil)
			if err != nil {
				return nil, err
			}
			// The rest of a food is left to `foods get`, to keep the rows short.
			var foods []struct {
				ID     int64           `json:"id"`
				Name   string          `json:"name"`
				Basis  string          `json:"basis"`
				Macros json.RawMessage `json:"macros"`
			}
			if err := json.Unmarshal(data, &foods); err != nil {
				return nil, fmt.Errorf("reading the foods: %w", err)
			}
			return foods, nil
		},
	},
	{
		Name:     "foods search",
		Summary:  "Search the owner's foods and the Catalog by name.",
		Options:  []Param{{Name: "query", Required: true, Help: "Only those whose name has words starting with each of these; the Catalog needs two letters or more"}},
		Examples: []string{`ziva-cli foods search --query "rolled oats"`},
		Uses:     []Use{{searchFoods, []string{"q"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, searchFoods, map[string]string{"q": call.Text("query")}, nil)
		},
	},
	{
		Name:     "foods find-barcode",
		Summary:  "Find the owner's food with a barcode, or else the Catalog's product. source is none when neither has it.",
		Args:     []Param{{Name: "barcode", Help: "8 to 14 digits, as EAN, UPC or GTIN-14"}},
		Examples: []string{"ziva-cli foods find-barcode 5900000000004"},
		Uses:     []Use{{findFoodByBarcode, []string{"code"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			code := call.Text("barcode")
			if len(code) < 8 || len(code) > 14 || strings.Trim(code, "0123456789") != "" {
				return nil, wrongUsage(call.command, fmt.Sprintf("<barcode> must be 8 to 14 digits, not %q", code), "Give only the digits of the barcode, without spaces or dashes.")
			}
			return call.Send(ctx, findFoodByBarcode, map[string]string{"code": code}, nil)
		},
	},
	{
		Name:     "foods get",
		Summary:  "Read one food in full, with the revision that an edit needs.",
		Args:     []Param{foodID},
		Examples: []string{"ziva-cli foods get 42"},
		Uses:     []Use{{getFood, []string{"id"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, getFood, map[string]string{"id": call.Text("id")}, nil)
		},
	},
	{
		Name:    "foods create",
		Summary: "Save a new food and return it with its ID.",
		Input:   foodInput + "\nbarcode and portions can be left out.",
		Options: []Param{requestKeyOption},
		Examples: []string{
			"ziva-cli foods create < food.json",
			`printf '%s' '{"name":"Oats","basis":"g","macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7},"portions":[{"name":"cup","amount":90}]}' | ziva-cli foods create`,
		},
		Uses: []Use{{createFood, append([]string{requestKeyField}, foodBody...)}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			draft, err := call.ReadObject()
			if err != nil {
				return nil, err
			}
			return call.Send(ctx, createFood, nil, draft)
		},
	},
	{
		Name:    "foods edit",
		Summary: "Change the given fields of a food, keep the others, and return the saved food.",
		Args:    []Param{foodID},
		Options: []Param{revisionOption},
		Input: "Only the fields to change. A given macros or portions replaces all of it. null\n" +
			"clears barcode, and is refused for the other fields: [] empties portions.\n" + foodInput,
		Examples: []string{
			`printf '%s' '{"name":"Rolled oats"}' | ziva-cli foods edit 42 --revision 3`,
			"ziva-cli foods edit 42 --revision 3 < changes.json",
		},
		Uses: []Use{
			{getFood, []string{"id"}},
			{saveFood, append([]string{"id", "revision"}, foodBody...)},
		},
		Run: runEdit(edit{
			record: "food", get: getFood, save: saveFood,
			fields: foodFields, clearable: []string{"barcode"},
			empties: map[string]string{"portions": "[]"},
			forSave: func(food json.RawMessage) (map[string]json.RawMessage, error) { return pickFields(food, foodFields) },
		}),
	},
	{
		Name:    "foods delete",
		Summary: "Delete a food; ingredients linked to it stay, but no longer count. Needs --yes.",
		Args:    []Param{foodID},
		Options: withDeleteOptions(),
		Examples: []string{
			"ziva-cli foods delete 42 --dry-run",
			"ziva-cli foods delete 42 --yes",
		},
		Uses: []Use{{getFood, []string{"id"}}, {deleteFood, []string{"id", "dryRun"}}},
		Run: runDelete(readFoodDeletion, func(ctx context.Context, call *Call) error {
			_, err := call.Send(ctx, deleteFood, map[string]string{"id": call.Text("id")}, nil)
			return err
		}),
	},
}

// readFoodDeletion reads what deleting the food affects: the recipes that use
// it, whose ingredients become unlinked.
func readFoodDeletion(ctx context.Context, call *Call) (Deletion, error) {
	data, err := call.Send(ctx, getFood, map[string]string{"id": call.Text("id")}, nil)
	if err != nil {
		return Deletion{}, err
	}
	var food struct{ Name string }
	if err := json.Unmarshal(data, &food); err != nil {
		return Deletion{}, fmt.Errorf("reading the food to delete: %w", err)
	}
	data, err = call.Read(ctx, deleteFood, map[string]string{"id": call.Text("id"), "dryRun": "true"}, nil)
	if err != nil {
		return Deletion{}, err
	}
	var impact struct{ Recipes int }
	if err := json.Unmarshal(data, &impact); err != nil {
		return Deletion{}, fmt.Errorf("reading how many recipes use the food: %w", err)
	}
	return Deletion{
		Record:  map[string]any{"type": "food", "id": call.Number("id"), "name": food.Name},
		Effects: map[string]any{"recipesUsingFood": impact.Recipes},
	}, nil
}
