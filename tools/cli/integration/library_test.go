package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

// Recipe books and variant groups, which keep the recipe library in order.

// run runs a command that must succeed and returns its result object.
func run(t *testing.T, ziva *testsupport.Ziva, args ...string) map[string]any {
	t.Helper()
	return testsupport.Run(t, ziva.BaseURL, args...).Object(t)
}

// rows runs a command that must succeed and returns its result list.
func rows(t *testing.T, ziva *testsupport.Ziva, args ...string) []map[string]any {
	t.Helper()
	var list []map[string]any
	testsupport.Run(t, ziva.BaseURL, args...).Decode(t, &list)
	return list
}

func idOf(object map[string]any) string { return fmt.Sprint(object["id"]) }

func expect(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBooksAreCreatedListedReadAndRenamed(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	book := run(t, ziva, "books", "create", "--name", "Weeknight dinners")
	id := idOf(book)

	expect(t, rows(t, ziva, "books", "list"), []map[string]any{{"id": book["id"], "name": "Weeknight dinners", "recipeCount": 0.0}})
	expect(t, run(t, ziva, "books", "rename", id, "--name", "Quick dinners"), map[string]any{"id": book["id"], "name": "Quick dinners"})
	expect(t, run(t, ziva, "books", "get", id), map[string]any{
		"id": book["id"], "name": "Quick dinners", "recipeIds": []any{}, "variantGroupIds": []any{},
	})
	testsupport.Run(t, ziva.BaseURL, "books", "get", "999").Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "books", "rename", "999", "--name", "Soups").Fails(t, 1, "not_found")
}

func TestATakenBookNameIsRefusedWithItsOwnCode(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	run(t, ziva, "books", "create", "--name", "Soups")
	other := run(t, ziva, "books", "create", "--name", "Stews")

	for _, args := range [][]string{
		{"books", "create", "--name", "SOUPS"},
		{"books", "rename", idOf(other), "--name", "soups"},
	} {
		problem := testsupport.Run(t, ziva.BaseURL, args...).Fails(t, 1, "name_taken")
		if len(problem.Errors) != 1 || problem.Errors[0].Location != "name" {
			t.Errorf("%q: errors = %v, want one at name", args, problem.Errors)
		}
	}
	testsupport.Run(t, ziva.BaseURL, "books", "create", "--name", " ").Fails(t, 1, "validation_failed")
}

func TestBooksTakeRecipesAndVariantGroupsInAndOut(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	book := run(t, ziva, "books", "create", "--name", "Soups")
	id := idOf(book)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	group := run(t, ziva, "variant-groups", "create", "--name", "Broths")
	recipeID, groupID := fmt.Sprint(recipe.ID), idOf(group)

	expect(t, run(t, ziva, "books", "add-recipe", id, "--recipe", recipeID),
		map[string]any{"status": "added", "bookId": book["id"], "recipeId": float64(recipe.ID)})
	expect(t, run(t, ziva, "books", "add-variant-group", id, "--variant-group", groupID),
		map[string]any{"status": "added", "bookId": book["id"], "variantGroupId": group["id"]})
	filed := run(t, ziva, "books", "get", id)
	expect(t, filed["recipeIds"], []any{float64(recipe.ID)})
	expect(t, filed["variantGroupIds"], []any{group["id"]})

	expect(t, run(t, ziva, "books", "remove-recipe", id, "--recipe", recipeID),
		map[string]any{"status": "removed", "bookId": book["id"], "recipeId": float64(recipe.ID)})
	expect(t, run(t, ziva, "books", "remove-variant-group", id, "--variant-group", groupID),
		map[string]any{"status": "removed", "bookId": book["id"], "variantGroupId": group["id"]})
	emptied := run(t, ziva, "books", "get", id)
	expect(t, emptied["recipeIds"], []any{})
	expect(t, emptied["variantGroupIds"], []any{})

	for _, args := range [][]string{
		{"books", "add-recipe", id, "--recipe", "999"},
		{"books", "remove-recipe", "999", "--recipe", recipeID},
		{"books", "add-variant-group", id, "--variant-group", "999"},
		{"books", "remove-variant-group", "999", "--variant-group", groupID},
	} {
		testsupport.Run(t, ziva.BaseURL, args...).Fails(t, 1, "not_found")
	}
}

func TestBooksDeleteNeedsYesAndKeepsTheRecipes(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	book := run(t, ziva, "books", "create", "--name", "Soups")
	id := idOf(book)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	run(t, ziva, "books", "add-recipe", id, "--recipe", fmt.Sprint(recipe.ID))
	record := map[string]any{"type": "recipe-book", "id": book["id"], "name": "Soups"}
	effects := map[string]any{"unfiledRecipeIds": []any{float64(recipe.ID)}, "unfiledVariantGroupIds": []any{}}

	problem := testsupport.Run(t, ziva.BaseURL, "books", "delete", id).Fails(t, 1, "confirmation_required")
	expect(t, problem.Details, map[string]any{"record": record, "effects": effects})
	expect(t, run(t, ziva, "books", "delete", id, "--dry-run", "--yes"),
		map[string]any{"status": "dry_run", "record": record, "effects": effects})
	run(t, ziva, "books", "get", id)

	expect(t, run(t, ziva, "books", "delete", id, "--yes"), map[string]any{"status": "deleted", "record": record, "effects": effects})
	testsupport.Run(t, ziva.BaseURL, "books", "get", id).Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "books", "delete", id, "--yes").Fails(t, 1, "not_found")
	run(t, ziva, "recipes", "get", fmt.Sprint(recipe.ID))
}

func TestVariantGroupsAreCreatedListedAndRenamed(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	group := run(t, ziva, "variant-groups", "create", "--name", "Porridge")
	other := run(t, ziva, "variant-groups", "create", "--name", "Chili")

	renamed := run(t, ziva, "variant-groups", "rename", idOf(group), "--name", "Oat porridge")
	expect(t, renamed, map[string]any{"id": group["id"], "name": "Oat porridge"})
	expect(t, rows(t, ziva, "variant-groups", "list"), []map[string]any{other, renamed})

	testsupport.Run(t, ziva.BaseURL, "variant-groups", "create", "--name", "chili").Fails(t, 1, "name_taken")
	testsupport.Run(t, ziva.BaseURL, "variant-groups", "rename", idOf(group), "--name", "CHILI").Fails(t, 1, "name_taken")
	testsupport.Run(t, ziva.BaseURL, "variant-groups", "rename", "999", "--name", "Soup").Fails(t, 1, "not_found")
}

func TestVariantGroupsTakeRecipesInAndOut(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	group := run(t, ziva, "variant-groups", "create", "--name", "Porridge")
	recipe := ziva.CreateRecipe(t, "Apple porridge")
	id, recipeID := idOf(group), fmt.Sprint(recipe.ID)

	added := run(t, ziva, "variant-groups", "add-recipe", id, "--recipe", recipeID)
	expect(t, added["variantGroup"], map[string]any{"id": group["id"], "name": "Porridge"})
	removed := run(t, ziva, "variant-groups", "remove-recipe", id, "--recipe", recipeID)
	expect(t, removed["variantGroup"], nil)

	testsupport.Run(t, ziva.BaseURL, "variant-groups", "remove-recipe", id, "--recipe", recipeID).Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "variant-groups", "add-recipe", "999", "--recipe", recipeID).Fails(t, 1, "not_found")
}

// groupWithMeals is a variant group of one recipe that a plan has in two meals.
func groupWithMeals(t *testing.T, ziva *testsupport.Ziva) (group map[string]any, recipe testsupport.Recipe, plan map[string]any) {
	t.Helper()
	group = run(t, ziva, "variant-groups", "create", "--name", "Porridge")
	recipe = ziva.CreateRecipe(t, "Apple porridge")
	run(t, ziva, "variant-groups", "add-recipe", idOf(group), "--recipe", fmt.Sprint(recipe.ID))
	var mealTypes []struct{ ID int64 }
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/meal-types", nil), &mealTypes); err != nil || len(mealTypes) == 0 {
		t.Fatalf("meal types %v: %v", mealTypes, err)
	}
	plan = decodeObject(t, ziva.Request(t, http.MethodPost, "/plans", map[string]any{"name": "Sample week"}))
	meal := map[string]any{"mealTypeId": mealTypes[0].ID, "recipeId": recipe.ID, "servings": 1}
	ziva.Request(t, http.MethodPut, "/plans/"+idOf(plan), map[string]any{
		"revision": plan["revision"], "name": "Sample week", "cookOrder": []int64{},
		"days": []any{map[string]any{"label": "Day 1", "meals": []any{meal, meal}}},
	})
	return group, recipe, plan
}

func TestVariantGroupsDeleteNeedsTheChoiceAndShowsWhatItAffects(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	group, recipe, plan := groupWithMeals(t, ziva)
	id := idOf(group)
	record := map[string]any{"type": "variant-group", "id": group["id"], "name": "Porridge"}
	effects := func(choice any, placeholders float64) map[string]any {
		return map[string]any{
			"recipes":          []any{map[string]any{"id": float64(recipe.ID), "name": "Apple porridge"}},
			"plans":            []any{map[string]any{"planId": plan["id"], "planName": "Sample week", "mealCount": 2.0}},
			"recipeChoice":     choice,
			"placeholderMeals": placeholders,
		}
	}

	// A dry run needs no choice and tells what deleting the recipes would do.
	expect(t, run(t, ziva, "variant-groups", "delete", id, "--dry-run"),
		map[string]any{"status": "dry_run", "record": record, "effects": effects(nil, 2)})
	expect(t, run(t, ziva, "variant-groups", "delete", id, "--recipes", "keep", "--dry-run", "--yes"),
		map[string]any{"status": "dry_run", "record": record, "effects": effects("keep", 0)})

	for _, options := range [][]string{nil, {"--yes"}} {
		problem := testsupport.Run(t, ziva.BaseURL, append([]string{"variant-groups", "delete", id}, options...)...).Fails(t, 2, "wrong_usage")
		if !strings.Contains(problem.Message, "--recipes") {
			t.Errorf("message %q does not name --recipes", problem.Message)
		}
	}
	problem := testsupport.Run(t, ziva.BaseURL, "variant-groups", "delete", id, "--recipes", "delete").Fails(t, 1, "confirmation_required")
	expect(t, problem.Details, map[string]any{"record": record, "effects": effects("delete", 2)})
	expect(t, len(rows(t, ziva, "variant-groups", "list")), 1)
	run(t, ziva, "recipes", "get", fmt.Sprint(recipe.ID))
}

func TestVariantGroupsDeleteKeepsOrDeletesTheRecipesAsChosen(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	kept, keptRecipe, _ := groupWithMeals(t, ziva)
	run(t, ziva, "variant-groups", "delete", idOf(kept), "--recipes", "keep", "--yes")
	expect(t, run(t, ziva, "recipes", "get", fmt.Sprint(keptRecipe.ID))["variantGroup"], nil)

	gone := run(t, ziva, "variant-groups", "create", "--name", "Chili")
	chili := ziva.CreateRecipe(t, "Bean chili")
	run(t, ziva, "variant-groups", "add-recipe", idOf(gone), "--recipe", fmt.Sprint(chili.ID))
	run(t, ziva, "variant-groups", "delete", idOf(gone), "--recipes", "delete", "--yes")
	testsupport.Run(t, ziva.BaseURL, "recipes", "get", fmt.Sprint(chili.ID)).Fails(t, 1, "not_found")
	expect(t, rows(t, ziva, "variant-groups", "list"), []map[string]any{})

	// A group without recipes needs no choice.
	empty := run(t, ziva, "variant-groups", "create", "--name", "Stew")
	expect(t, run(t, ziva, "variant-groups", "delete", idOf(empty), "--yes")["effects"],
		map[string]any{"recipes": []any{}, "plans": []any{}, "recipeChoice": nil, "placeholderMeals": 0.0})
	testsupport.Run(t, ziva.BaseURL, "variant-groups", "delete", idOf(empty), "--yes").Fails(t, 1, "not_found")
}
