package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

// groceryLists reads the lists as Ziva holds them.
func groceryLists(t *testing.T, ziva *testsupport.Ziva) []map[string]any {
	t.Helper()
	var lists []map[string]any
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/grocery-lists", nil), &lists); err != nil {
		t.Fatal(err)
	}
	return lists
}

// groceryList creates a list with an item per line of text, and returns its ID.
func groceryList(t *testing.T, ziva *testsupport.Ziva, text string) string {
	t.Helper()
	created := decodeObject(t, ziva.Request(t, http.MethodPost, "/grocery-lists", map[string]any{"name": "Shop"}))
	id := fmt.Sprint(created["id"])
	if text != "" {
		ziva.Request(t, http.MethodPost, "/grocery-lists/"+id+"/items", map[string]any{"text": text})
	}
	return id
}

func TestGroceriesCreateListGetAndRename(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	created := testsupport.Run(t, ziva.BaseURL, "groceries", "create", "--name", "Saturday shop").Object(t)
	if created["name"] != "Saturday shop" || created["appliedKeys"] != nil || created["key"] != nil {
		t.Errorf("created %v, want the list without the device's bookkeeping", created)
	}
	id := fmt.Sprint(created["id"])

	var rows []map[string]any
	testsupport.Run(t, ziva.BaseURL, "groceries", "list").Decode(t, &rows)
	if len(rows) != 1 || rows[0]["name"] != "Saturday shop" || rows[0]["key"] != nil {
		t.Errorf("rows = %v", rows)
	}
	renamed := testsupport.Run(t, ziva.BaseURL, "groceries", "rename", id, "--name", "Sunday shop").Object(t)
	got := testsupport.Run(t, ziva.BaseURL, "groceries", "get", id).Object(t)
	if renamed["name"] != "Sunday shop" || got["name"] != "Sunday shop" {
		t.Errorf("renamed %v, then read %v", renamed, got)
	}

	testsupport.Run(t, ziva.BaseURL, "groceries", "get", "999").Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "groceries", "rename", "999", "--name", "Shop").Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "groceries", "rename", id, "--name", " ").Fails(t, 1, "validation_failed")
}

// dalRecipe saves a recipe for 2 servings and returns its ID.
func dalRecipe(t *testing.T, ziva *testsupport.Ziva) string {
	t.Helper()
	recipe := decodeObject(t, ziva.Request(t, http.MethodPost, "/recipes", map[string]any{
		"name": "Dal", "servings": 2,
		"ingredients": []map[string]any{{"amount": 200, "unit": "g", "name": "Red lentils", "uncounted": true}},
	}))
	return fmt.Sprint(recipe["id"])
}

// planOf saves a plan with one meal of 2 servings of a recipe and returns its ID.
func planOf(t *testing.T, ziva *testsupport.Ziva, recipeID string) string {
	t.Helper()
	var mealTypes []map[string]any
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/meal-types", nil), &mealTypes); err != nil {
		t.Fatal(err)
	}
	plan := decodeObject(t, ziva.Request(t, http.MethodPost, "/plans", map[string]any{"name": "Sample week"}))
	ziva.Request(t, http.MethodPut, fmt.Sprintf("/plans/%v", plan["id"]), map[string]any{
		"name": "Sample week", "revision": plan["revision"], "cookOrder": []any{},
		"days": []map[string]any{{"label": "Monday", "meals": []map[string]any{
			{"mealTypeId": mealTypes[0]["id"], "recipeId": json.Number(recipeID), "servings": 2},
		}}},
	})
	return fmt.Sprint(plan["id"])
}

// setCurrentPlan makes a plan current, or none when planID is empty.
func setCurrentPlan(t *testing.T, ziva *testsupport.Ziva, planID string) {
	t.Helper()
	var id any
	if planID != "" {
		id = json.Number(planID)
	}
	ziva.Request(t, http.MethodPut, "/current-plan", map[string]any{"planId": id})
}

func TestGroceriesCreateFromAPlan(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	plan := planOf(t, ziva, dalRecipe(t, ziva))

	created := testsupport.Run(t, ziva.BaseURL, "groceries", "create", "--plan", plan).Object(t)
	items, _ := created["items"].([]any)
	if created["name"] != "Sample week" || len(items) != 1 || items[0].(map[string]any)["name"] != "red lentils" {
		t.Errorf("created %v, want the plan's name and groceries", created)
	}
	testsupport.Run(t, ziva.BaseURL, "groceries", "create", "--plan", "999").Fails(t, 1, "not_found")

	testsupport.Run(t, ziva.BaseURL, "groceries", "create", "--plan", "current").Fails(t, 1, "no_current_plan")
	setCurrentPlan(t, ziva, plan)
	if fromCurrent := testsupport.Run(t, ziva.BaseURL, "groceries", "create", "--plan", "current").Object(t); fromCurrent["name"] != "Sample week" {
		t.Errorf("created %v, want the current plan's name", fromCurrent)
	}
	if got := len(groceryLists(t, ziva)); got != 2 {
		t.Errorf("Ziva has %d lists, want only the two that succeeded", got)
	}
}

func TestGroceriesAddPlan(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	plan := planOf(t, ziva, dalRecipe(t, ziva))
	id := groceryList(t, ziva, "bread")

	added := testsupport.Run(t, ziva.BaseURL, "groceries", "add-plan", id, "--plan", plan).Object(t)
	if len(added["items"].([]any)) != 2 || added["appliedKeys"] != nil {
		t.Errorf("added = %v, want the whole list without the device's bookkeeping", added)
	}
	wantItems(t, ziva, id, "bread", "200 g red lentils")
	testsupport.Run(t, ziva.BaseURL, "groceries", "check", id, "--items", itemID(t, ziva, id, "red lentils")).Object(t)

	testsupport.Run(t, ziva.BaseURL, "groceries", "add-plan", id, "--plan", "current").Fails(t, 1, "no_current_plan")
	setCurrentPlan(t, ziva, plan)
	testsupport.Run(t, ziva.BaseURL, "groceries", "add-plan", id, "--plan", "current").Object(t)
	wantItems(t, ziva, id, "bread", "400 g red lentils")

	testsupport.Run(t, ziva.BaseURL, "groceries", "add-plan", id, "--plan", "999").Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "groceries", "add-plan", "999", "--plan", plan).Fails(t, 1, "not_found")
	wantItems(t, ziva, id, "bread", "400 g red lentils")
}

func TestGroceriesAddRecipe(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := dalRecipe(t, ziva)
	id := groceryList(t, ziva, "")
	add := func(listID, recipeID, servings string) testsupport.Result {
		t.Helper()
		return testsupport.Run(t, ziva.BaseURL, "groceries", "add-recipe", listID, "--recipe", recipeID, "--servings", servings)
	}

	add(id, recipe, "1.5").Object(t)
	wantItems(t, ziva, id, "150 g red lentils")
	add(id, recipe, "1.5").Object(t)
	wantItems(t, ziva, id, "300 g red lentils")

	problem := add(id, recipe, "0").Fails(t, 1, "validation_failed")
	if len(problem.Errors) != 1 || problem.Errors[0].Location != "servings" {
		t.Errorf("errors = %v, want the servings named", problem.Errors)
	}
	add(id, "999", "1").Fails(t, 1, "not_found")
	add("999", recipe, "1").Fails(t, 1, "not_found")
	wantItems(t, ziva, id, "300 g red lentils")
}

func TestAPlanOrRecipeIsAddedOnceWhenTheAnswerIsLost(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := dalRecipe(t, ziva)
	plan := planOf(t, ziva, recipe)
	for _, args := range [][]string{
		{"add-plan", "--plan", plan},
		{"add-recipe", "--recipe", recipe, "--servings", "2"},
	} {
		id := groceryList(t, ziva, "")
		args = append([]string{"groceries", args[0], id}, args[1:]...)
		problem := testsupport.Run(t, ziva.LosingAnswers(t, 2), args...).Fails(t, 1, "outcome_unknown")
		wantItems(t, ziva, id, "200 g red lentils")

		// What was checked since stays checked.
		testsupport.Run(t, ziva.BaseURL, "groceries", "check", id, "--items", itemID(t, ziva, id, "red lentils")).Object(t)
		testsupport.Run(t, ziva.BaseURL, append(args, "--request-key", fmt.Sprint(problem.Details["requestKey"]))...).Object(t)
		wantItems(t, ziva, id, "[x] 200 g red lentils")
	}
}

// Another plan may be current by the time the command is repeated.
func TestAnUnknownOutcomeNamesThePlanThatWasCurrent(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	plan := planOf(t, ziva, dalRecipe(t, ziva))
	setCurrentPlan(t, ziva, plan)
	id := groceryList(t, ziva, "")
	problem := testsupport.Run(t, ziva.LosingAnswers(t, 2), "groceries", "add-plan", id, "--plan", "current").Fails(t, 1, "outcome_unknown")
	if fmt.Sprint(problem.Details["planId"]) != plan || !strings.Contains(problem.Fix, plan+" in place of current") {
		t.Errorf("problem = %+v, want the plan %s that current meant", problem, plan)
	}
}

func TestGroceriesDeleteNeedsConfirmation(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "milk\nbread")

	preview := testsupport.Run(t, ziva.BaseURL, "groceries", "delete", id, "--dry-run").Object(t)
	problem := testsupport.Run(t, ziva.BaseURL, "groceries", "delete", id).Fails(t, 1, "confirmation_required")
	effects := map[string]any{"items": float64(2), "itemsToBuy": float64(2)}
	if preview["status"] != "dry_run" || !reflect.DeepEqual(preview["effects"], effects) || !reflect.DeepEqual(problem.Details["effects"], effects) {
		t.Errorf("preview %v, refusal %v, want effects %v", preview, problem.Details, effects)
	}
	if got := len(groceryLists(t, ziva)); got != 1 {
		t.Fatalf("Ziva has %d lists after the preview and refusal, want 1", got)
	}

	deleted := testsupport.Run(t, ziva.BaseURL, "groceries", "delete", id, "--yes").Object(t)
	if deleted["status"] != "deleted" || len(groceryLists(t, ziva)) != 0 {
		t.Errorf("deleted %v, lists %v", deleted, groceryLists(t, ziva))
	}
	testsupport.Run(t, ziva.BaseURL, "groceries", "delete", id, "--yes").Fails(t, 1, "not_found")
}

func TestAGroceryListChangeWhoseAnswerIsLostIsAppliedOnce(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	created := testsupport.Run(t, ziva.LosingAnswers(t, 1), "groceries", "create", "--name", "Shop").Object(t)
	if got := len(groceryLists(t, ziva)); got != 1 {
		t.Fatalf("Ziva has %d lists after a repeated create, want 1", got)
	}
	id := fmt.Sprint(created["id"])
	testsupport.Run(t, ziva.LosingAnswers(t, 1), "groceries", "rename", id, "--name", "Market").Object(t)
	testsupport.Run(t, ziva.LosingAnswers(t, 1), "groceries", "delete", id, "--yes").Object(t)
	if got := len(groceryLists(t, ziva)); got != 0 {
		t.Errorf("Ziva has %d lists after a repeated delete, want none", got)
	}
}

func TestAGroceryListChangeCanBeRepeatedWithItsKey(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	repeat := func(args ...string) map[string]any {
		t.Helper()
		problem := testsupport.Run(t, ziva.LosingAnswers(t, 2), args...).Fails(t, 1, "outcome_unknown")
		key, _ := problem.Details["requestKey"].(string)
		if key == "" {
			t.Fatalf("problem = %+v, want its request key", problem)
		}
		return testsupport.Run(t, ziva.BaseURL, append(args, "--request-key", key)...).Object(t)
	}

	created := repeat("groceries", "create", "--name", "Shop")
	if got := len(groceryLists(t, ziva)); got != 1 {
		t.Fatalf("Ziva has %d lists, want 1", got)
	}
	id := fmt.Sprint(created["id"])
	repeat("groceries", "rename", id, "--name", "Market")
	deleted := repeat("groceries", "delete", id, "--yes")
	if deleted["status"] != "deleted" || len(groceryLists(t, ziva)) != 0 {
		t.Errorf("deleted %v, lists %v", deleted, groceryLists(t, ziva))
	}
}

// items reads a list's items as "amount unit name", checked ones with "[x]".
func items(t *testing.T, ziva *testsupport.Ziva, listID string) []string {
	t.Helper()
	var list struct {
		Items []struct {
			ID      int64
			Name    string
			Amount  *float64
			Unit    string
			Checked bool
		}
	}
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/grocery-lists/"+listID, nil), &list); err != nil {
		t.Fatal(err)
	}
	lines := []string{}
	for _, item := range list.Items {
		parts := []string{}
		if item.Checked {
			parts = append(parts, "[x]")
		}
		if item.Amount != nil {
			parts = append(parts, fmt.Sprint(*item.Amount))
		}
		if item.Unit != "" {
			parts = append(parts, item.Unit)
		}
		lines = append(lines, strings.Join(append(parts, item.Name), " "))
	}
	return lines
}

// itemID is the ID of the item with a name.
func itemID(t *testing.T, ziva *testsupport.Ziva, listID, name string) string {
	t.Helper()
	list := decodeObject(t, ziva.Request(t, http.MethodGet, "/grocery-lists/"+listID, nil))
	for _, item := range list["items"].([]any) {
		if item := item.(map[string]any); item["name"] == name {
			return fmt.Sprint(item["id"])
		}
	}
	t.Fatalf("list %s has no item %q: %v", listID, name, list["items"])
	return ""
}

func wantItems(t *testing.T, ziva *testsupport.Ziva, listID string, want ...string) {
	t.Helper()
	if got := items(t, ziva, listID); !slices.Equal(got, want) {
		t.Errorf("items = %q, want %q", got, want)
	}
}

func TestGroceriesPreviewAndAddItems(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "")
	const input = `{"text":"2l milk\nbread"}`

	var preview []map[string]any
	testsupport.RunJSON(t, ziva.BaseURL, input, "groceries", "preview-items", id).Decode(t, &preview)
	if len(preview) != 2 || preview[0]["name"] != "milk" || preview[0]["amount"] != float64(2) || preview[0]["unit"] != "l" {
		t.Errorf("preview = %v", preview)
	}
	wantItems(t, ziva, id)

	added := testsupport.RunJSON(t, ziva.BaseURL, input, "groceries", "add-items", id).Object(t)
	if len(added["items"].([]any)) != 2 || added["items"].([]any)[0].(map[string]any)["addKeys"] != nil {
		t.Errorf("added = %v, want two items without add keys", added)
	}
	wantItems(t, ziva, id, "2 l milk", "bread")

	var doubtful []struct {
		Name     string
		Amount   *float64
		Warnings []struct{ Code string }
	}
	testsupport.RunJSON(t, ziva.BaseURL, `{"text":"1 1/2 cup flour"}`, "groceries", "preview-items", id).Decode(t, &doubtful)
	if len(doubtful) != 1 || doubtful[0].Name != "1 1/2 cup flour" || doubtful[0].Amount != nil ||
		len(doubtful[0].Warnings) != 1 || doubtful[0].Warnings[0].Code != "malformed_amount" {
		t.Errorf("preview = %+v, want the whole line, no amount and a warning", doubtful)
	}

	testsupport.RunJSON(t, ziva.BaseURL, `{"text":" "}`, "groceries", "add-items", id).Fails(t, 1, "validation_failed")
	testsupport.RunJSON(t, ziva.BaseURL, input, "groceries", "add-items", "999").Fails(t, 1, "not_found")
	testsupport.RunJSON(t, ziva.BaseURL, input, "groceries", "preview-items", "999").Fails(t, 1, "not_found")
}

func TestItemsAreAddedOnceWhenTheAnswerIsLost(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "")
	testsupport.RunJSON(t, ziva.LosingAnswers(t, 1), `{"text":"2l milk"}`, "groceries", "add-items", id).Object(t)
	wantItems(t, ziva, id, "2 l milk")
}

// Ziva's own repeat of an add sets its items' checks again, which would uncheck
// what was checked since.
func TestRepeatingAnAddKeepsChecksMadeSince(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "")
	const input = `{"text":"2l milk"}`
	problem := testsupport.RunJSON(t, ziva.LosingAnswers(t, 2), input, "groceries", "add-items", id).Fails(t, 1, "outcome_unknown")
	testsupport.Run(t, ziva.BaseURL, "groceries", "check", id, "--items", itemID(t, ziva, id, "milk")).Object(t)

	testsupport.RunJSON(t, ziva.BaseURL, input, "groceries", "add-items", id, "--request-key", fmt.Sprint(problem.Details["requestKey"])).Object(t)
	wantItems(t, ziva, id, "[x] 2 l milk")
}

func TestGroceriesEditItem(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "2l milk")
	milk := itemID(t, ziva, id, "milk")
	edit := func(baseURL string, args ...string) testsupport.Result {
		t.Helper()
		return testsupport.Run(t, baseURL, append([]string{"groceries", "edit-item", id, "--item", milk}, args...)...)
	}

	edit(ziva.BaseURL, "--amount", "1.5", "--name", "oat milk").Object(t)
	wantItems(t, ziva, id, "1.5 l oat milk")
	edit(ziva.BaseURL, "--unit=", "--no-amount").Object(t)
	wantItems(t, ziva, id, "oat milk")
	edit(ziva.LosingAnswers(t, 1), "--text", "3l soy milk").Object(t)
	wantItems(t, ziva, id, "3 l soy milk")

	testsupport.Run(t, ziva.BaseURL, "groceries", "edit-item", id, "--item", "999", "--name", "tea").Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "groceries", "edit-item", "999", "--item", milk, "--name", "tea").Fails(t, 1, "not_found")
	edit(ziva.BaseURL, "--name", " ").Fails(t, 1, "validation_failed")

	// Repeated under its key, a change is not made again over a later one, even
	// though the item it names may be gone by then.
	problem := edit(ziva.LosingAnswers(t, 2), "--name", "rice milk").Fails(t, 1, "outcome_unknown")
	edit(ziva.BaseURL, "--name", "almond milk").Object(t)
	ziva.Request(t, http.MethodPost, "/grocery-lists/"+id+"/item-changes", map[string]any{"key": "other", "itemId": json.Number(milk), "name": "cream"})
	edit(ziva.BaseURL, "--name", "rice milk", "--request-key", fmt.Sprint(problem.Details["requestKey"])).Object(t)
	wantItems(t, ziva, id, "3 l cream")
}

func TestGroceriesCheckAndUncheck(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "milk\nbread\ntea")
	milk, bread := itemID(t, ziva, id, "milk"), itemID(t, ziva, id, "bread")

	testsupport.Run(t, ziva.BaseURL, "groceries", "check", id, "--items", milk+","+bread).Object(t)
	wantItems(t, ziva, id, "[x] milk", "[x] bread", "tea")
	testsupport.Run(t, ziva.BaseURL, "groceries", "uncheck", id, "--items", milk).Object(t)
	wantItems(t, ziva, id, "milk", "[x] bread", "tea")

	// An unknown item stops the whole change, which Ziva would half make.
	problem := testsupport.Run(t, ziva.BaseURL, "groceries", "check", id, "--items", milk+",999").Fails(t, 1, "not_found")
	if problem.Details["itemId"] != float64(999) {
		t.Errorf("details = %v, want the missing item", problem.Details)
	}
	wantItems(t, ziva, id, "milk", "[x] bread", "tea")

	// A check takes no key, so it is never sent again by itself.
	problem = testsupport.Run(t, ziva.LosingAnswers(t, 1), "groceries", "check", id, "--items", milk).Fails(t, 1, "outcome_unknown")
	if problem.Details["requestKey"] != nil {
		t.Errorf("details = %v, want no key", problem.Details)
	}
}

func TestGroceriesMoveItems(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "milk\nbread\ntea\nsoap")
	milk, tea, soap := itemID(t, ziva, id, "milk"), itemID(t, ziva, id, "tea"), itemID(t, ziva, id, "soap")

	testsupport.Run(t, ziva.BaseURL, "groceries", "move-items", id, "--items", tea+","+soap, "--top").Object(t)
	wantItems(t, ziva, id, "tea", "soap", "milk", "bread")
	testsupport.Run(t, ziva.BaseURL, "groceries", "move-items", id, "--items", tea, "--bottom").Object(t)
	wantItems(t, ziva, id, "soap", "milk", "bread", "tea")
	testsupport.Run(t, ziva.LosingAnswers(t, 1), "groceries", "move-items", id, "--items", tea, "--after", milk).Object(t)
	wantItems(t, ziva, id, "soap", "milk", "tea", "bread")

	testsupport.Run(t, ziva.BaseURL, "groceries", "move-items", id, "--items", "999", "--top").Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "groceries", "move-items", id, "--items", tea, "--after", "999").Fails(t, 1, "not_found")
	wantItems(t, ziva, id, "soap", "milk", "tea", "bread")
}

func TestGroceriesRemoveAnItemAndUndo(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "milk\nbread")

	// The answer lost and the removal repeated, the token of the first send comes back.
	removed := testsupport.Run(t, ziva.LosingAnswers(t, 1), "groceries", "remove-item", id, "--item", itemID(t, ziva, id, "milk")).Object(t)
	wantItems(t, ziva, id, "bread")
	token, _ := removed["undoToken"].(string)
	if token == "" || removed["list"].(map[string]any)["appliedKeys"] != nil {
		t.Fatalf("removed = %v, want an undo token and the list", removed)
	}
	testsupport.Run(t, ziva.LosingAnswers(t, 1), "groceries", "undo-removal", id, "--token", token).Object(t)
	wantItems(t, ziva, id, "milk", "bread")

	problem := testsupport.Run(t, ziva.BaseURL, "groceries", "undo-removal", id, "--token", token).Fails(t, 1, "refused")
	if !strings.Contains(problem.Fix, "add-items") {
		t.Errorf("fix = %q, want how to put the item back", problem.Fix)
	}
	testsupport.Run(t, ziva.BaseURL, "groceries", "remove-item", id, "--item", "999").Fails(t, 1, "not_found")
}

func TestARemovalRepeatedWithItsKeyAnswersTheSameToken(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := groceryList(t, ziva, "milk")
	milk := itemID(t, ziva, id, "milk")
	problem := testsupport.Run(t, ziva.LosingAnswers(t, 2), "groceries", "remove-item", id, "--item", milk).Fails(t, 1, "outcome_unknown")

	removed := testsupport.Run(t, ziva.BaseURL, "groceries", "remove-item", id, "--item", milk, "--request-key", fmt.Sprint(problem.Details["requestKey"])).Object(t)
	testsupport.Run(t, ziva.BaseURL, "groceries", "undo-removal", id, "--token", fmt.Sprint(removed["undoToken"])).Object(t)
	wantItems(t, ziva, id, "milk")
}
