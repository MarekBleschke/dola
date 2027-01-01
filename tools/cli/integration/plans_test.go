package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

// createPlan makes an empty made-up plan through Ziva's API.
func createPlan(t *testing.T, ziva *testsupport.Ziva, name string) string {
	t.Helper()
	plan := decodeObject(t, ziva.Request(t, http.MethodPost, "/plans", map[string]any{"name": name}))
	return fmt.Sprint(plan["id"])
}

// createFilledPlan makes a plan with one day that holds one placeholder meal.
func createFilledPlan(t *testing.T, ziva *testsupport.Ziva, name string) string {
	t.Helper()
	id := createPlan(t, ziva, name)
	ziva.Request(t, http.MethodPut, "/plans/"+id, map[string]any{
		"revision": 1, "name": name, "cookOrder": []any{},
		"days": []any{map[string]any{"label": "Mon", "meals": []any{
			map[string]any{"mealTypeId": firstMealType(t, ziva), "recipeId": nil, "placeholderName": "Leftovers", "servings": 1},
		}}},
	})
	return id
}

func firstMealType(t *testing.T, ziva *testsupport.Ziva) int64 {
	t.Helper()
	var types []struct{ ID int64 }
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/meal-types", nil), &types); err != nil || len(types) == 0 {
		t.Fatalf("reading the meal types: %v", err)
	}
	return types[0].ID
}

func readPlan(t *testing.T, ziva *testsupport.Ziva, id string) map[string]any {
	t.Helper()
	return decodeObject(t, ziva.Request(t, http.MethodGet, "/plans/"+id, nil))
}

func planCount(t *testing.T, ziva *testsupport.Ziva) int {
	t.Helper()
	var rows []any
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/plans", nil), &rows); err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

func TestPlansListAndGetShowWhatZivaHolds(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")

	var rows []map[string]any
	testsupport.Run(t, ziva.BaseURL, "plans", "list").Decode(t, &rows)
	if len(rows) != 1 || rows[0]["name"] != "Sample week" || rows[0]["dayCount"] != float64(1) {
		t.Errorf("list = %v, want one row for the plan", rows)
	}
	if got := testsupport.Run(t, ziva.BaseURL, "plans", "get", id).Object(t); !reflect.DeepEqual(got, readPlan(t, ziva, id)) {
		t.Errorf("get = %v, want the plan document", got)
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "get", "999").Fails(t, 1, "not_found")
}

func TestPlansViewReturnsOnlyThePartAsked(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")
	whole := testsupport.Run(t, ziva.BaseURL, "plans", "view", id).Object(t)
	want := decodeObject(t, ziva.Request(t, http.MethodGet, "/plans/"+id+"/view", nil))
	if !reflect.DeepEqual(whole, want) {
		t.Errorf("view = %v, want %v", whole, want)
	}
	for _, part := range []string{"summary", "groceries", "guide", "warnings"} {
		got := testsupport.Run(t, ziva.BaseURL, "plans", "view", id, "--only", part).Object(t)
		if len(got) != 2 || !reflect.DeepEqual(got["plan"], want["plan"]) || !reflect.DeepEqual(got[part], want[part]) {
			t.Errorf("view --only %s = %v, want the plan and %s alone", part, got, part)
		}
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "view", "999").Fails(t, 1, "not_found")
}

func TestPlansCreateAndDuplicateSaveOnce(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	created := testsupport.Run(t, ziva.LosingAnswers(t, 1), "plans", "create", "--name", "Sample week").Object(t)
	if created["name"] != "Sample week" || planCount(t, ziva) != 1 {
		t.Fatalf("created %v, and Ziva has %d plans; want one", created, planCount(t, ziva))
	}
	refused := testsupport.Run(t, ziva.BaseURL, "plans", "create", "--name", "  ").Fails(t, 1, "validation_failed")
	if len(refused.Errors) != 1 || refused.Errors[0].Location != "name" {
		t.Errorf("problem = %+v, want one at name", refused)
	}

	source := createFilledPlan(t, ziva, "Filled week")
	lost := testsupport.Run(t, ziva.LosingAnswers(t, 2), "plans", "duplicate", source).Fails(t, 1, "outcome_unknown")
	key, _ := lost.Details["requestKey"].(string)
	copied := testsupport.Run(t, ziva.BaseURL, "plans", "duplicate", source, "--request-key", key).Object(t)
	if copied["name"] != "Filled week (copy)" || planCount(t, ziva) != 3 {
		t.Errorf("duplicate = %v, and Ziva has %d plans; want one copy", copied, planCount(t, ziva))
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "duplicate", source, "--name", "Spare week", "--request-key", key).Fails(t, 1, "key_reused")
	named := testsupport.Run(t, ziva.BaseURL, "plans", "duplicate", source, "--name", "Spare week").Object(t)
	if named["name"] != "Spare week" {
		t.Errorf("duplicate = %v, want the given name", named)
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "duplicate", "999").Fails(t, 1, "not_found")
}

func TestPlansRenameKeepsTheRest(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")
	before := readPlan(t, ziva, id)
	renamed := testsupport.Run(t, ziva.BaseURL, "plans", "rename", id, "--name", "Other week").Object(t)
	if renamed["name"] != "Other week" || !reflect.DeepEqual(renamed["days"], before["days"]) {
		t.Errorf("rename = %v, want the new name and the days kept", renamed)
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "rename", id, "--name", " ").Fails(t, 1, "validation_failed")
}

func TestPlansEditFillsManyDaysAndTheCookOrderInOneSave(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")
	soup, stew := ziva.CreateRecipe(t, "Soup"), ziva.CreateRecipe(t, "Stew")
	mealType := firstMealType(t, ziva)
	kept := readPlan(t, ziva, id)["days"].([]any)[0].(map[string]any)

	changes, err := json.Marshal(map[string]any{
		"days": []any{
			kept,
			map[string]any{"label": "Tue", "meals": []any{map[string]any{"mealTypeId": mealType, "recipeId": soup.ID, "servings": 2}}},
			map[string]any{"label": "Wed", "meals": []any{map[string]any{"mealTypeId": mealType, "recipeId": stew.ID, "servings": 2}}},
		},
		"cookOrder": []any{stew.ID, soup.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	saved := testsupport.RunJSON(t, ziva.BaseURL, string(changes), "plans", "edit", id, "--revision", "2").Object(t)
	days := saved["days"].([]any)
	first := days[0].(map[string]any)
	if saved["name"] != "Sample week" || saved["revision"] != float64(3) || len(days) != 3 ||
		first["id"] != kept["id"] || !reflect.DeepEqual(first["meals"], kept["meals"]) ||
		!reflect.DeepEqual(saved["cookOrder"], []any{float64(stew.ID), float64(soup.ID)}) {
		t.Errorf("saved = %v", saved)
	}

	// A field left out stays.
	renamed := testsupport.RunJSON(t, ziva.BaseURL, `{"name":"Other week"}`, "plans", "edit", id, "--revision", "3").Object(t)
	if !reflect.DeepEqual(renamed["days"], saved["days"]) || !reflect.DeepEqual(renamed["cookOrder"], saved["cookOrder"]) {
		t.Errorf("edit = %v, want days and cook order kept", renamed)
	}

	stale := testsupport.RunJSON(t, ziva.BaseURL, `{"days":[]}`, "plans", "edit", id, "--revision", "3").Fails(t, 1, "revision_conflict")
	if fmt.Sprint(stale.Details["currentRevision"]) != "4" {
		t.Errorf("problem = %+v, want the current revision", stale)
	}
	invalid := testsupport.RunJSON(t, ziva.BaseURL, `{"days":[{"id":99999,"label":"Mon","meals":[]}]}`, "plans", "edit", id, "--revision", "4").Fails(t, 1, "validation_failed")
	if len(invalid.Errors) != 1 || invalid.Errors[0].Location != "days[0].id" {
		t.Errorf("problem = %+v, want one at days[0].id", invalid)
	}
	if !reflect.DeepEqual(readPlan(t, ziva, id), renamed) {
		t.Error("a refused edit changed the plan")
	}
	// A meal without a recipe says so with null, as the help does.
	placeholder := fmt.Sprintf(`{"days":[{"label":"Mon","meals":[{"mealTypeId":%d,"recipeId":null,"placeholderName":"Out","servings":1}]}]}`, mealType)
	testsupport.RunJSON(t, ziva.BaseURL, placeholder, "plans", "edit", id, "--revision", "4").Object(t)
}

func TestPlansDeleteNeedsYesAndSaysWhatGoes(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")
	record := map[string]any{"type": "plan", "id": float64(1), "name": "Sample week"}
	effects := map[string]any{"days": float64(1), "meals": float64(1)}

	refused := testsupport.Run(t, ziva.BaseURL, "plans", "delete", id).Fails(t, 1, "confirmation_required")
	if !reflect.DeepEqual(refused.Details["record"], record) || !reflect.DeepEqual(refused.Details["effects"], effects) {
		t.Errorf("problem = %+v", refused)
	}
	preview := testsupport.Run(t, ziva.BaseURL, "plans", "delete", id, "--yes", "--dry-run").Object(t)
	if preview["status"] != "dry_run" || !reflect.DeepEqual(preview["effects"], effects) || planCount(t, ziva) != 1 {
		t.Errorf("dry run = %v with %d plans left", preview, planCount(t, ziva))
	}
	deleted := testsupport.Run(t, ziva.BaseURL, "plans", "delete", id, "--yes").Object(t)
	if deleted["status"] != "deleted" || !reflect.DeepEqual(deleted["record"], record) || planCount(t, ziva) != 0 {
		t.Errorf("delete = %v with %d plans left", deleted, planCount(t, ziva))
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "delete", id, "--yes").Fails(t, 1, "not_found")
}
