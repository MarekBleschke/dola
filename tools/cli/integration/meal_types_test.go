package integration_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

func mealTypeNames(t *testing.T, ziva *testsupport.Ziva) (names []string, ids []string) {
	t.Helper()
	for _, row := range rows(t, ziva, "meal-types", "list") {
		names = append(names, row["name"].(string))
		ids = append(ids, idOf(row))
	}
	return names, ids
}

func TestMealTypesAreAddedRenamedAndReordered(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	before, _ := mealTypeNames(t, ziva)

	added := run(t, ziva, "meal-types", "create", "--name", "Post-workout shake")
	expect(t, added, map[string]any{"id": added["id"], "name": "Post-workout shake", "mealCount": 0.0})
	expect(t, run(t, ziva, "meal-types", "rename", idOf(added), "--name", "Shake"),
		map[string]any{"id": added["id"], "name": "Shake", "mealCount": 0.0})

	_, ids := mealTypeNames(t, ziva)
	order := append([]string{ids[len(ids)-1]}, ids[:len(ids)-1]...)
	var reordered []map[string]any
	testsupport.Run(t, ziva.BaseURL, "meal-types", "reorder", "--ids", strings.Join(order, ",")).Decode(t, &reordered)
	names, _ := mealTypeNames(t, ziva)
	expect(t, names, append([]string{"Shake"}, before...))
	expect(t, reordered[0]["name"], "Shake")

	testsupport.Run(t, ziva.BaseURL, "meal-types", "reorder", "--ids", ids[0]).Fails(t, 1, "validation_failed")
	testsupport.Run(t, ziva.BaseURL, "meal-types", "create", "--name", "shake").Fails(t, 1, "name_taken")
	testsupport.Run(t, ziva.BaseURL, "meal-types", "rename", ids[0], "--name", "SHAKE").Fails(t, 1, "name_taken")
	testsupport.Run(t, ziva.BaseURL, "meal-types", "rename", "999", "--name", "Brunch").Fails(t, 1, "not_found")
}

// usedMealType adds a meal type and gives a plan two meals of it.
func usedMealType(t *testing.T, ziva *testsupport.Ziva) map[string]any {
	t.Helper()
	shake := run(t, ziva, "meal-types", "create", "--name", "Shake")
	recipe := ziva.CreateRecipe(t, "Berry shake")
	plan := decodeObject(t, ziva.Request(t, http.MethodPost, "/plans", map[string]any{"name": "Sample week"}))
	meal := map[string]any{"mealTypeId": shake["id"], "recipeId": recipe.ID, "servings": 1}
	ziva.Request(t, http.MethodPut, "/plans/"+idOf(plan), map[string]any{
		"revision": plan["revision"], "name": "Sample week", "cookOrder": []int64{},
		"days": []any{map[string]any{"label": "Day 1", "meals": []any{meal, meal}}},
	})
	return shake
}

func TestMealTypesDeleteNeedsATargetForAUsedTypeAndYes(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	shake := usedMealType(t, ziva)
	id := idOf(shake)
	first := rows(t, ziva, "meal-types", "list")[0]
	record := map[string]any{"type": "meal-type", "id": shake["id"], "name": "Shake"}
	effects := map[string]any{"movedMeals": 2.0, "reassignTo": map[string]any{"id": first["id"], "name": first["name"]}}

	// A dry run needs no target and says how many meals need one.
	expect(t, run(t, ziva, "meal-types", "delete", id, "--dry-run"), map[string]any{
		"status": "dry_run", "record": record, "effects": map[string]any{"movedMeals": 2.0, "reassignTo": nil},
	})
	for _, options := range [][]string{nil, {"--yes"}} {
		problem := testsupport.Run(t, ziva.BaseURL, append([]string{"meal-types", "delete", id}, options...)...).Fails(t, 2, "wrong_usage")
		if !strings.Contains(problem.Message, "--reassign-to") {
			t.Errorf("message %q does not name --reassign-to", problem.Message)
		}
	}
	target := []string{"meal-types", "delete", id, "--reassign-to", idOf(first)}
	problem := testsupport.Run(t, ziva.BaseURL, target...).Fails(t, 1, "confirmation_required")
	expect(t, problem.Details, map[string]any{"record": record, "effects": effects})
	testsupport.Run(t, ziva.BaseURL, "meal-types", "delete", id, "--reassign-to", "999", "--dry-run").Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "meal-types", "delete", id, "--reassign-to", id, "--yes").Fails(t, 2, "wrong_usage")

	expect(t, run(t, ziva, append(target, "--yes")...), map[string]any{"status": "deleted", "record": record, "effects": effects})
	for _, row := range rows(t, ziva, "meal-types", "list") {
		if row["id"] == first["id"] {
			expect(t, row["mealCount"], 2.0)
		}
		if row["id"] == shake["id"] {
			t.Errorf("the meal type %v is still listed", row)
		}
	}
	testsupport.Run(t, ziva.BaseURL, "meal-types", "delete", id, "--yes").Fails(t, 1, "not_found")
}

func TestMealTypesDeleteOfAnUnusedTypeNeedsNoTargetAndKeepsTheLast(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	_, ids := mealTypeNames(t, ziva)
	for _, id := range ids[1:] {
		expect(t, run(t, ziva, "meal-types", "delete", id, "--yes")["effects"], map[string]any{"movedMeals": 0.0, "reassignTo": nil})
	}
	for _, option := range []string{"--yes", "--dry-run"} {
		testsupport.Run(t, ziva.BaseURL, "meal-types", "delete", fmt.Sprint(ids[0]), option).Fails(t, 1, "conflict")
	}
}
