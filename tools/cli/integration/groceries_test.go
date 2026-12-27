package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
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

func TestGroceriesCreateFromAPlan(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := decodeObject(t, ziva.Request(t, http.MethodPost, "/recipes", map[string]any{
		"name": "Dal", "servings": 2,
		"ingredients": []map[string]any{{"amount": 200, "unit": "g", "name": "Red lentils", "uncounted": true}},
	}))
	var mealTypes []map[string]any
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/meal-types", nil), &mealTypes); err != nil {
		t.Fatal(err)
	}
	plan := decodeObject(t, ziva.Request(t, http.MethodPost, "/plans", map[string]any{"name": "Sample week"}))
	ziva.Request(t, http.MethodPut, fmt.Sprintf("/plans/%v", plan["id"]), map[string]any{
		"name": "Sample week", "revision": plan["revision"], "cookOrder": []any{},
		"days": []map[string]any{{"label": "Monday", "meals": []map[string]any{
			{"mealTypeId": mealTypes[0]["id"], "recipeId": recipe["id"], "servings": 2},
		}}},
	})

	created := testsupport.Run(t, ziva.BaseURL, "groceries", "create", "--plan", fmt.Sprint(plan["id"])).Object(t)
	items, _ := created["items"].([]any)
	if created["name"] != "Sample week" || len(items) != 1 || items[0].(map[string]any)["name"] != "red lentils" {
		t.Errorf("created %v, want the plan's name and groceries", created)
	}
	testsupport.Run(t, ziva.BaseURL, "groceries", "create", "--plan", "999").Fails(t, 1, "not_found")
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
