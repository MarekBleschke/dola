package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

const recipeEditUsage = "ziva-cli [--base-url URL] recipes edit --revision REV ID < changes.json"

var errRecipeConflict = errors.New("recipe revision conflict")

var recipeEditFields = []string{"name", "servings", "tags", "macroOverride", "ingredients", "description", "variantGroupId"}

func editRecipe(ctx context.Context, client *zivaapi.Client, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("recipes edit", flag.ContinueOnError)
	flags.SetOutput(stderr)
	revision := flags.Int64("revision", 0, "recipe revision originally read")
	flags.Usage = func() { fmt.Fprintln(stderr, "usage: "+recipeEditUsage) }
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrUsage, err)
	}
	if flags.NArg() != 1 || *revision <= 0 {
		return fmt.Errorf("%w: usage: %s", ErrUsage, recipeEditUsage)
	}
	id, err := strconv.ParseInt(flags.Arg(0), 10, 64)
	if err != nil || id <= 0 {
		return fmt.Errorf("%w: recipe ID must be a positive integer", ErrUsage)
	}

	changes, err := readRecipeChanges(stdin)
	if err != nil {
		return err
	}
	current, err := client.GetRecipe(ctx, id)
	if err != nil {
		return err
	}
	var read struct {
		Revision int64 `json:"revision"`
	}
	if err := json.Unmarshal(current, &read); err != nil {
		return fmt.Errorf("reading Ziva recipe %d revision: %w", id, err)
	}
	if read.Revision != *revision {
		return writeRecipeConflict(stdout, id, *revision, read.Revision)
	}
	document, err := recipeForSave(current)
	if err != nil {
		return fmt.Errorf("reading Ziva recipe %d for edit: %w", id, err)
	}

	for field, value := range changes {
		document[field] = value
	}
	// The API accepts an omitted override to restore computed macros.
	if string(document["macroOverride"]) == "null" {
		delete(document, "macroOverride")
	}
	document["revision"] = json.RawMessage(strconv.FormatInt(*revision, 10))
	saved, err := client.Request(ctx, http.MethodPut, "/recipes/"+strconv.FormatInt(id, 10), document)
	var responseError *zivaapi.ResponseError
	if errors.As(err, &responseError) && responseError.StatusCode == http.StatusConflict {
		return writeRecipeConflict(stdout, id, *revision, 0)
	}
	if err != nil {
		return err
	}
	return writeJSON(stdout, saved)
}

func writeRecipeConflict(stdout io.Writer, id, expected, current int64) error {
	conflict := struct {
		Code             string `json:"code"`
		Status           int    `json:"status"`
		RecipeID         int64  `json:"recipeId"`
		ExpectedRevision int64  `json:"expectedRevision"`
		CurrentRevision  int64  `json:"currentRevision,omitempty"`
	}{
		Code: "revision_conflict", Status: http.StatusConflict,
		RecipeID: id, ExpectedRevision: expected, CurrentRevision: current,
	}
	if err := writeJSON(stdout, conflict); err != nil {
		return err
	}
	return errRecipeConflict
}

func readRecipeChanges(stdin io.Reader) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(stdin)
	var changes map[string]json.RawMessage
	if err := decoder.Decode(&changes); err != nil {
		return nil, fmt.Errorf("%w: reading recipe changes: %v", ErrUsage, err)
	}
	if len(changes) == 0 {
		return nil, fmt.Errorf("%w: recipe changes must be a non-empty JSON object", ErrUsage)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return nil, fmt.Errorf("%w: expected one JSON object with recipe changes", ErrUsage)
	}

	for field := range changes {
		if !slices.Contains(recipeEditFields, field) {
			return nil, fmt.Errorf("%w: recipe field %q cannot be edited", ErrUsage, field)
		}
	}
	return changes, nil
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
	document := make(map[string]json.RawMessage, len(recipeEditFields)+1)
	for _, field := range recipeEditFields {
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
