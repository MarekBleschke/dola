package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

var (
	listRecipes  = Operation{"list-recipes", "GET", "/recipes"}
	getRecipe    = Operation{"get-recipe", "GET", "/recipes/{id}"}
	createRecipe = Operation{"create-recipe", "POST", "/recipes"}
	saveRecipe   = Operation{"save-recipe", "PUT", "/recipes/{id}"}
	deleteRecipe = Operation{"delete-recipe", "DELETE", "/recipes/{id}"}

	duplicateRecipe = Operation{"duplicate-recipe-as-variant", "POST", "/recipes/{id}/duplicate-as-variant"}

	parseIngredient     = Operation{"parse-ingredient", "POST", "/ingredients/parse"}
	parseIngredientList = Operation{"parse-ingredient-list", "POST", "/ingredients/parse-list"}
)

// recipeFields are the writable fields of a recipe, as JSON input names them.
var recipeFields = []string{"name", "servings", "tags", "description", "variantGroupId", "macroOverride", "ingredients"}

// recipeBody is recipeFields as the API's innermost fields.
var recipeBody = []string{
	"name", "servings", "tags", "description", "variantGroupId",
	"macroOverride.calories", "macroOverride.protein", "macroOverride.carbs", "macroOverride.fat",
	"ingredients.amount", "ingredients.unit", "ingredients.name",
	"ingredients.foodId", "ingredients.catalogKey", "ingredients.uncounted",
	"ingredients.newFood.name", "ingredients.newFood.basis",
	"ingredients.newFood.macros.calories", "ingredients.newFood.macros.protein",
	"ingredients.newFood.macros.carbs", "ingredients.newFood.macros.fat",
	"ingredients.newFood.portion.name", "ingredients.newFood.portion.amount",
}

const recipeInput = `Fields:
  name            text
  servings        number above 0, default 1
  tags            list of texts
  description     text
  variantGroupId  number, or null for a recipe outside any variant group
  macroOverride   macros per serving: calories, protein, carbs and fat, all four
  ingredients     list of rows in order, with amounts for all servings together:
                  amount, unit, name, and at most one of
                    foodId      link to a food
                    catalogKey  link to a Catalog product (product.key in foods search)
                    newFood     create a food and link to it: name, basis (g or ml),
                                macros per 100 of the basis, and maybe portion
                                (name, amount)
                    uncounted   true keeps the row unlinked
                  With none of them, Ziva links the name as it was linked last time.`

var recipeID = Param{Name: "id", Kind: Positive, Help: "The recipe's ID, from recipes list"}

var recipeCommands = []Command{
	{
		Name:    "recipes list",
		Summary: "List or search recipes, sorted by name.",
		Options: []Param{{Name: "query", Help: "Only recipes whose name, or variant group's name, has words starting with each of these"}},
		Examples: []string{
			`ziva-cli recipes list --query "lentil soup"`,
			"ziva-cli recipes list",
		},
		Uses: []Use{{listRecipes, []string{"q"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, listRecipes, map[string]string{"q": call.Text("query")}, nil)
		},
	},
	{
		Name:     "recipes get",
		Summary:  "Read one recipe in full, with the revision that an edit needs.",
		Args:     []Param{recipeID},
		Examples: []string{"ziva-cli recipes get 42"},
		Uses:     []Use{{getRecipe, []string{"id"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, getRecipe, map[string]string{"id": call.Text("id")}, nil)
		},
	},
	{
		Name:    "recipes create",
		Summary: "Save a new recipe and return it with its ID.",
		Input:   recipeInput,
		Options: []Param{requestKeyOption},
		Examples: []string{
			"ziva-cli recipes create < recipe.json",
			`printf '%s' '{"name":"Porridge","ingredients":[{"amount":60,"unit":"g","name":"Oats"}]}' | ziva-cli recipes create`,
		},
		Uses: []Use{{createRecipe, append([]string{requestKeyField}, recipeBody...)}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			// Ziva checks the draft, so that every problem comes back at once.
			draft, err := call.ReadObject()
			if err != nil {
				return nil, err
			}
			return call.Send(ctx, createRecipe, nil, draft)
		},
	},
	{
		Name:    "recipes duplicate",
		Summary: "Copy a recipe into a new variant in the same variant group, and return the copy.",
		Args:    []Param{recipeID},
		Options: []Param{{Name: "name", Required: true, Help: "The copy's name"}, requestKeyOption},
		Examples: []string{
			`ziva-cli recipes duplicate 42 --name "Lentil soup with spinach"`,
		},
		Uses: []Use{{duplicateRecipe, []string{"id", "name", requestKeyField}}},
		Run:  runRecipesDuplicate,
	},
	{
		Name:    "recipes edit",
		Summary: "Change the given fields of a recipe, keep the others, and return the saved recipe.",
		Args:    []Param{recipeID},
		Options: []Param{{Name: "revision", Kind: Positive, Required: true, Help: "The revision you read; an older one than Ziva's is refused"}},
		Input: "Only the fields to change. A given list replaces the whole list. null clears\n" +
			"macroOverride and variantGroupId, [] clears a list.\n" + recipeInput,
		Examples: []string{
			`printf '%s' '{"name":"Weeknight lentil soup"}' | ziva-cli recipes edit 42 --revision 3`,
			"ziva-cli recipes edit 42 --revision 3 < changes.json",
		},
		Uses: []Use{
			{getRecipe, []string{"id"}},
			{saveRecipe, append([]string{"id", "revision"}, recipeBody...)},
		},
		Run: runRecipesEdit,
	},
	{
		Name:    "recipes delete",
		Summary: "Delete a recipe; its meals in plans become placeholders. Needs --yes.",
		Args:    []Param{recipeID},
		Options: withDeleteOptions(),
		Examples: []string{
			"ziva-cli recipes delete 42 --dry-run",
			"ziva-cli recipes delete 42 --yes",
		},
		Uses: []Use{{getRecipe, []string{"id"}}, {deleteRecipe, []string{"id"}}},
		Run: runDelete(readRecipeDeletion, func(ctx context.Context, call *Call) error {
			_, err := call.Send(ctx, deleteRecipe, map[string]string{"id": call.Text("id")}, nil)
			return err
		}),
	},
	{
		Name:    "recipes parse-ingredient",
		Summary: "Have Ziva read one line as an ingredient, with its warnings. Saves nothing.",
		Args:    []Param{{Name: "line", Help: "Such as \"60g oats\", the unit against its amount; write -- before a line that starts with a dash"}},
		Examples: []string{
			`ziva-cli recipes parse-ingredient "60g oats"`,
		},
		Uses: []Use{{parseIngredient, []string{"line"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, parseIngredient, nil, map[string]string{"line": call.Text("line")})
		},
	},
	{
		Name:    "recipes parse-ingredient-list",
		Summary: "Have Ziva read a pasted ingredient list, one row per line, with warnings. Saves nothing.",
		Input: "Fields:\n" +
			"  text  the pasted list, one ingredient per line; Ziva removes list markers",
		Examples: []string{
			`printf '%s' '{"text":"60g oats\n200ml milk"}' | ziva-cli recipes parse-ingredient-list`,
			"ziva-cli recipes parse-ingredient-list < list.json",
		},
		Uses: []Use{{parseIngredientList, []string{"text"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			input, err := call.ReadObject()
			if err != nil {
				return nil, err
			}
			return call.Send(ctx, parseIngredientList, nil, input)
		},
	},
}

func runRecipesDuplicate(ctx context.Context, call *Call) (any, error) {
	copied, err := call.Send(ctx, duplicateRecipe, map[string]string{"id": call.Text("id")}, map[string]string{"name": call.Text("name")})
	if isStatus(err, http.StatusConflict) {
		return nil, &Error{
			Code: codeConflict, Status: http.StatusConflict, Details: map[string]any{"id": call.Number("id")},
			Message: fmt.Sprintf("recipe %d is in no variant group, so it can't have variants; nothing was saved", call.Number("id")),
			Fix:     "Ask the owner which variant group it belongs to, set its variantGroupId with `ziva-cli recipes edit`, then run this again.",
		}
	}
	return copied, err
}

func runRecipesEdit(ctx context.Context, call *Call) (any, error) {
	changes, err := call.ReadObject()
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return nil, call.wrongInput("the changes are empty")
	}
	for field := range changes {
		if !slices.Contains(recipeFields, field) {
			return nil, call.wrongInput(fmt.Sprintf("a recipe has no field %q to edit; the fields are %s", field, strings.Join(recipeFields, ", ")))
		}
	}

	id := map[string]string{"id": call.Text("id")}
	current, err := call.Send(ctx, getRecipe, id, nil)
	if err != nil {
		return nil, err
	}
	var read struct{ Revision int64 }
	if err := json.Unmarshal(current, &read); err != nil {
		return nil, fmt.Errorf("reading the recipe's revision: %w", err)
	}
	if read.Revision != call.Number("revision") {
		return nil, recipeConflict(call, read.Revision)
	}
	document, err := recipeForSave(current)
	if err != nil {
		return nil, fmt.Errorf("reading the recipe to edit: %w", err)
	}
	for field, value := range changes {
		document[field] = value
	}
	// The API takes no null here: leaving the override out clears it.
	if string(document["macroOverride"]) == "null" {
		delete(document, "macroOverride")
	}
	document["revision"] = json.RawMessage(strconv.FormatInt(read.Revision, 10))
	saved, err := call.Send(ctx, saveRecipe, id, document)
	if isStatus(err, http.StatusConflict) {
		return nil, recipeConflict(call, 0)
	}
	return saved, err
}

// recipeConflict refuses an edit of an old revision. current is 0 when the
// recipe changed during the save, so that its revision isn't known.
func recipeConflict(call *Call, current int64) *Error {
	details := map[string]any{"id": call.Number("id"), "expectedRevision": call.Number("revision")}
	if current > 0 {
		details["currentRevision"] = current
	}
	return &Error{
		Code: codeRevisionConflict, Status: http.StatusConflict, Details: details,
		Message: fmt.Sprintf("recipe %d is no longer at revision %d; nothing was saved", call.Number("id"), call.Number("revision")),
		Fix:     fmt.Sprintf("Read it again with `ziva-cli recipes get %d` and check that the change still fits before you save it with the new revision.", call.Number("id")),
	}
}

// recipeUse is a plan with meals that use a recipe.
type recipeUse struct {
	PlanID    int64  `json:"planId"`
	PlanName  string `json:"planName"`
	MealCount int    `json:"mealCount"`
}

// readRecipeDeletion reads what deleting the recipe affects: the plans that use
// it, whose meals with it become placeholders.
func readRecipeDeletion(ctx context.Context, call *Call) (Deletion, error) {
	data, err := call.Send(ctx, getRecipe, map[string]string{"id": call.Text("id")}, nil)
	if err != nil {
		return Deletion{}, err
	}
	var recipe struct {
		Name   string
		UsedBy []recipeUse
	}
	if err := json.Unmarshal(data, &recipe); err != nil {
		return Deletion{}, fmt.Errorf("reading the recipe to delete: %w", err)
	}
	meals := 0
	for _, use := range recipe.UsedBy {
		meals += use.MealCount
	}
	return Deletion{
		Record:  map[string]any{"type": "recipe", "id": call.Number("id"), "name": recipe.Name},
		Effects: map[string]any{"plans": recipe.UsedBy, "placeholderMeals": meals},
	}, nil
}

// recipeForSave translates the read-only recipe document to the API's writable
// fields, preserving order and the actual food reference on each ingredient.
func recipeForSave(data json.RawMessage) (map[string]json.RawMessage, error) {
	var current map[string]json.RawMessage
	if err := json.Unmarshal(data, &current); err != nil {
		return nil, err
	}
	var reply struct {
		VariantGroup *struct {
			ID int64 `json:"id"`
		} `json:"variantGroup"`
		Ingredients []struct {
			Amount float64 `json:"amount"`
			Unit   string  `json:"unit"`
			Name   string  `json:"name"`
			Food   *struct {
				ID int64 `json:"id"`
			} `json:"food"`
		} `json:"ingredients"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, err
	}

	type ingredientDraft struct {
		Amount    float64 `json:"amount"`
		Unit      string  `json:"unit,omitempty"`
		Name      string  `json:"name"`
		FoodID    *int64  `json:"foodId,omitempty"`
		Uncounted bool    `json:"uncounted,omitempty"`
	}
	ingredients := make([]ingredientDraft, 0, len(reply.Ingredients))
	for _, row := range reply.Ingredients {
		draft := ingredientDraft{Amount: row.Amount, Unit: row.Unit, Name: row.Name}
		if row.Food != nil {
			draft.FoodID = &row.Food.ID
		} else {
			draft.Uncounted = true
		}
		ingredients = append(ingredients, draft)
	}
	encodedIngredients, err := json.Marshal(ingredients)
	if err != nil {
		return nil, err
	}
	document := make(map[string]json.RawMessage, len(recipeFields)+1)
	for _, field := range recipeFields {
		if value, ok := current[field]; ok {
			document[field] = value
		}
	}
	document["ingredients"] = encodedIngredients
	if reply.VariantGroup != nil {
		document["variantGroupId"] = json.RawMessage(strconv.FormatInt(reply.VariantGroup.ID, 10))
	}
	return document, nil
}
