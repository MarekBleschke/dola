package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

func TestRecipesListFindsEveryRecipeWithTheName(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	first := ziva.CreateRecipe(t, "Lentil soup")
	second := ziva.CreateRecipe(t, "Lentil soup")
	third := ziva.CreateRecipe(t, "Soup with red lentils")
	risotto := ziva.CreateRecipe(t, "Mushroom risotto")
	accented := ziva.CreateRecipe(t, "Płatki owsiane")
	// Found by its variant group's name, not its own.
	group := decodeObject(t, ziva.Request(t, http.MethodPost, "/variant-groups", map[string]any{"name": "Breakfast"}))
	grouped := decodeObject(t, ziva.Request(t, http.MethodPost, "/recipes", map[string]any{"name": "Toast", "variantGroupId": group["id"]}))
	toast := int64(grouped["id"].(float64))

	for _, test := range []struct {
		args []string
		want []int64
	}{
		{nil, []int64{first.ID, second.ID, third.ID, risotto.ID, accented.ID, toast}},
		{[]string{"--query", "break"}, []int64{toast}},
		{[]string{"--query", "soup lent"}, []int64{first.ID, second.ID, third.ID}},
		{[]string{"--query", "plat ows"}, []int64{accented.ID}},
		{[]string{"--query", "pancakes"}, []int64{}},
	} {
		var rows []struct{ ID int64 }
		result := testsupport.Run(t, ziva.BaseURL, append([]string{"recipes", "list"}, test.args...)...)
		result.Decode(t, &rows)
		got := []int64{}
		for _, row := range rows {
			got = append(got, row.ID)
		}
		slices.Sort(got)
		if rows == nil || !slices.Equal(got, test.want) {
			t.Errorf("recipes list %q returned IDs %v, want %v: %s", test.args, got, test.want, result.Stdout)
		}
	}
}

func TestRecipesListReturnsShortRows(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	ziva.Request(t, http.MethodPost, "/recipes", json.RawMessage(`{
		"name":"Porridge","description":"Simmer.","ingredients":[{"amount":60,"unit":"g","name":"Oats"}]
	}`))
	var rows []map[string]any
	testsupport.Run(t, ziva.BaseURL, "recipes", "list").Decode(t, &rows)
	want := []string{"id", "ingredientCount", "macros", "name", "servings", "tags", "usedByPlanCount", "variantGroup"}
	if len(rows) != 1 || !slices.Equal(slices.Sorted(maps.Keys(rows[0])), want) {
		t.Errorf("rows = %v, want one with only %q", rows, want)
	}
}

func TestRecipesDeleteNeedsYesAndChangesNothingWithoutIt(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	id := fmt.Sprint(recipe.ID)
	record := map[string]any{"type": "recipe", "id": float64(recipe.ID), "name": "Lentil soup"}

	problem := testsupport.Run(t, ziva.BaseURL, "recipes", "delete", id).Fails(t, 1, "confirmation_required")
	if !reflect.DeepEqual(problem.Details["record"], record) || problem.Details["effects"] == nil {
		t.Errorf("details = %v, want the recipe and what deleting it affects", problem.Details)
	}
	testsupport.Run(t, ziva.BaseURL, "recipes", "get", id).Object(t)

	deleted := testsupport.Run(t, ziva.BaseURL, "recipes", "delete", id, "--yes").Object(t)
	if deleted["status"] != "deleted" || !reflect.DeepEqual(deleted["record"], record) {
		t.Errorf("result = %v, want the deleted recipe", deleted)
	}
	testsupport.Run(t, ziva.BaseURL, "recipes", "get", id).Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "recipes", "delete", id, "--yes").Fails(t, 1, "not_found")
}

func TestRecipesDeleteDryRunNamesThePlansAndMealsItAffects(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	id := fmt.Sprint(recipe.ID)
	var mealTypes []struct{ ID int64 }
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/meal-types", nil), &mealTypes); err != nil || len(mealTypes) == 0 {
		t.Fatalf("meal types %v: %v", mealTypes, err)
	}
	plan := decodeObject(t, ziva.Request(t, http.MethodPost, "/plans", map[string]any{"name": "Sample week"}))
	meal := map[string]any{"mealTypeId": mealTypes[0].ID, "recipeId": recipe.ID, "servings": 1}
	planPath := fmt.Sprintf("/plans/%v", plan["id"])
	ziva.Request(t, http.MethodPut, planPath, map[string]any{
		"revision": plan["revision"], "name": "Sample week", "cookOrder": []int64{},
		"days": []any{
			map[string]any{"label": "Day 1", "meals": []any{meal}},
			map[string]any{"label": "Day 2", "meals": []any{meal}},
		},
	})
	before := string(ziva.Request(t, http.MethodGet, planPath, nil))

	// --dry-run wins over --yes.
	for _, options := range [][]string{{"--dry-run"}, {"--dry-run", "--yes"}} {
		got := testsupport.Run(t, ziva.BaseURL, append([]string{"recipes", "delete", id}, options...)...).Object(t)
		want := map[string]any{
			"status": "dry_run",
			"record": map[string]any{"type": "recipe", "id": float64(recipe.ID), "name": "Lentil soup"},
			"effects": map[string]any{
				"plans":            []any{map[string]any{"planId": plan["id"], "planName": "Sample week", "mealCount": float64(2)}},
				"placeholderMeals": float64(2),
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q = %v, want %v", options, got, want)
		}
	}
	testsupport.Run(t, ziva.BaseURL, "recipes", "get", id).Object(t)
	if after := string(ziva.Request(t, http.MethodGet, planPath, nil)); after != before {
		t.Errorf("the dry run changed the plan: %s", after)
	}
}

func TestRecipesParseIngredientReadsALineWithItsWarnings(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	read := testsupport.Run(t, ziva.BaseURL, "recipes", "parse-ingredient", "60g oats").Object(t)
	want := map[string]any{"amount": float64(60), "unit": "g", "name": "oats"}
	if !reflect.DeepEqual(read["ingredient"], want) || !reflect.DeepEqual(read["warnings"], []any{}) {
		t.Errorf("read %v, want %v without warnings", read, want)
	}
	doubtful := testsupport.Run(t, ziva.BaseURL, "recipes", "parse-ingredient", "60 g oats").Object(t)
	if warnings, _ := doubtful["warnings"].([]any); len(warnings) == 0 {
		t.Errorf("read %v, want a warning for a unit apart from its amount", doubtful)
	}
	for line, code := range map[string]string{"½ cup sugar": "malformed_amount", "0g flour": "zero_amount"} {
		var parsed struct{ Warnings []struct{ Code string } }
		testsupport.Run(t, ziva.BaseURL, "recipes", "parse-ingredient", line).Decode(t, &parsed)
		if len(parsed.Warnings) != 1 || parsed.Warnings[0].Code != code {
			t.Errorf("%q warned %v, want %s", line, parsed.Warnings, code)
		}
	}
}

func TestRecipesParseIngredientListReadsEachLine(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	var rows []struct {
		Ingredient struct{ Name string }
		Warnings   []struct{ Code, Message, Location string }
	}
	testsupport.RunJSON(t, ziva.BaseURL, `{"text":"- 60g oats\n- 200 ml milk\n"}`, "recipes", "parse-ingredient-list").Decode(t, &rows)
	if len(rows) != 2 || rows[0].Ingredient.Name != "oats" || rows[1].Ingredient.Name != "ml milk" || len(rows[1].Warnings) == 0 {
		t.Errorf("rows = %+v, want oats without markers, and a warning on the second", rows)
	}

	problem := testsupport.RunJSON(t, ziva.BaseURL, `{"text":"  "}`, "recipes", "parse-ingredient-list").Fails(t, 1, "validation_failed")
	if !strings.Contains(problem.Message, "at least one ingredient") {
		t.Errorf("message = %q", problem.Message)
	}
}

func TestRecipesGetReadsOneRecipe(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	got := testsupport.Run(t, ziva.BaseURL, "recipes", "get", fmt.Sprint(recipe.ID)).Object(t)
	if got["id"] != float64(recipe.ID) || got["name"] != "Lentil soup" || got["revision"] != float64(1) {
		t.Errorf("read %v, want Lentil soup with ID %d and revision 1", got, recipe.ID)
	}

	problem := testsupport.Run(t, ziva.BaseURL, "recipes", "get", "999").Fails(t, 1, "not_found")
	if problem.Status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", problem.Status)
	}
}

func TestRecipesCreateKeepsAnUncountedIngredientUnlinked(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	oats := decodeObject(t, ziva.Request(t, http.MethodPost, "/foods", json.RawMessage(`{
		"name":"Oats","basis":"g",
		"macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7}
	}`)))
	// This save makes Ziva remember the link from the name to the food.
	ziva.Request(t, http.MethodPost, "/recipes", json.RawMessage(fmt.Sprintf(`{
		"name":"Porridge","ingredients":[{"amount":60,"unit":"g","name":"Oats","foodId":%v}]
	}`, oats["id"])))

	created := testsupport.RunJSON(t, ziva.BaseURL, `{
		"name":"Apple granola",
		"servings":2,
		"ingredients":[{"amount":140,"unit":"g","name":"Oats","uncounted":true}],
		"macroOverride":{"calories":321.5,"protein":9,"carbs":42,"fat":12.5}
	}`, "recipes", "create").Object(t)

	saved := decodeObject(t, ziva.Request(t, http.MethodGet, fmt.Sprintf("/recipes/%v", created["id"]), nil))
	if !reflect.DeepEqual(created, saved) {
		t.Errorf("create returned %v, but Ziva holds %v", created, saved)
	}
	if saved["name"] != "Apple granola" || saved["servings"] != float64(2) {
		t.Errorf("saved the wrong recipe: %v", saved)
	}
	ingredients := saved["ingredients"].([]any)
	if len(ingredients) != 1 {
		t.Fatalf("saved ingredients %v, want one", ingredients)
	}
	row := ingredients[0].(map[string]any)
	if row["name"] != "Oats" || row["amount"] != float64(140) || row["unit"] != "g" || row["counted"] != false || row["food"] != nil {
		t.Errorf("oats should stay unlinked despite the remembered link: %v", row)
	}
	want := map[string]any{"calories": 321.5, "protein": float64(9), "carbs": float64(42), "fat": 12.5}
	if !reflect.DeepEqual(saved["macroOverride"], want) || !reflect.DeepEqual(saved["macros"], want) {
		t.Errorf("macros %v with override %v, want %v", saved["macros"], saved["macroOverride"], want)
	}
}

func TestRecipesCreatePassesOnEveryValidationProblem(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	problem := testsupport.RunJSON(t, ziva.BaseURL, `{"name":"","servings":0}`, "recipes", "create").Fails(t, 1, "validation_failed")
	locations := map[string]string{}
	for _, item := range problem.Errors {
		locations[item.Location] = item.Message
	}
	if problem.Status != http.StatusUnprocessableEntity || locations["servings"] != "Servings must be more than 0." || locations["name"] == "" {
		t.Errorf("problem = %+v, want status 422 with the name and servings", problem)
	}
}

func TestRecipesEditKeepsTheFieldsLeftOut(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	food := decodeObject(t, ziva.Request(t, http.MethodPost, "/foods", json.RawMessage(`{
		"name":"Lentils","basis":"g","macros":{"calories":120,"protein":9,"carbs":20,"fat":1}
	}`)))
	group := decodeObject(t, ziva.Request(t, http.MethodPost, "/variant-groups", json.RawMessage(`{"name":"Soups"}`)))
	recipe := decodeObject(t, ziva.Request(t, http.MethodPost, "/recipes", json.RawMessage(fmt.Sprintf(`{
		"name":"Lentil soup","servings":3.5,"tags":["dinner","batch"],
		"macroOverride":{"calories":320,"protein":18,"carbs":45,"fat":6},
		"description":"Simmer until soft.","variantGroupId":%v,
		"ingredients":[
			{"amount":160,"unit":"g","name":"Lentils","foodId":%v},
			{"amount":2,"unit":"pinches","name":"Lentils","foodId":%v},
			{"amount":1,"unit":"pinch","name":"Lentils","uncounted":true}
		]
	}`, group["id"], food["id"], food["id"]))))
	id := fmt.Sprint(recipe["id"])
	read := func() map[string]any {
		return decodeObject(t, ziva.Request(t, http.MethodGet, "/recipes/"+id, nil))
	}

	want := read()
	linkedUncounted := want["ingredients"].([]any)[1].(map[string]any)
	if linkedUncounted["food"] == nil || linkedUncounted["counted"] != false {
		t.Fatalf("expected a linked ingredient with no usable conversion: %v", linkedUncounted)
	}
	saved := testsupport.RunJSON(t, ziva.BaseURL, `{"name":"Weeknight lentil soup"}`, "recipes", "edit", id, "--revision", "1").Object(t)
	want["name"] = "Weeknight lentil soup"
	want["revision"] = float64(2)
	if readBack := read(); !reflect.DeepEqual(saved, want) || !reflect.DeepEqual(readBack, want) {
		t.Errorf("saved %v, read back %v, want %v", saved, readBack, want)
	}

	testsupport.RunJSON(t, ziva.BaseURL, `{"description":"","tags":[],"macroOverride":null,"variantGroupId":null}`,
		"recipes", "edit", id, "--revision", "2").Object(t)
	cleared := read()
	if cleared["description"] != "" || !reflect.DeepEqual(cleared["tags"], []any{}) ||
		cleared["macroOverride"] != nil || cleared["variantGroup"] != nil {
		t.Errorf("read back %v, want empty description, tags, macro override and variant group", cleared)
	}
}

func TestRecipesEditRefusesAnOldRevision(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	id := fmt.Sprint(recipe.ID)
	newer := testsupport.RunJSON(t, ziva.BaseURL, `{"description":"Simmer for 25 minutes."}`, "recipes", "edit", id, "--revision", "1").Object(t)

	problem := testsupport.RunJSON(t, ziva.BaseURL, `{"description":"Stale"}`, "recipes", "edit", id, "--revision", "1").Fails(t, 1, "revision_conflict")
	want := map[string]any{"id": float64(recipe.ID), "expectedRevision": float64(1), "currentRevision": float64(2)}
	if problem.Status != http.StatusConflict || !reflect.DeepEqual(problem.Details, want) {
		t.Errorf("problem = %+v, want status 409 with details %v", problem, want)
	}
	if readBack := testsupport.Run(t, ziva.BaseURL, "recipes", "get", id).Object(t); !reflect.DeepEqual(readBack, newer) {
		t.Errorf("read back %v after the stale edit, want %v", readBack, newer)
	}
}

func TestRecipesEditRefusesARecipeChangedDuringTheSave(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	id := fmt.Sprint(recipe.ID)
	target, err := url.Parse(ziva.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			// Someone else saves after the edit's read but before its save.
			competing, err := http.NewRequest(http.MethodPut, ziva.BaseURL+r.URL.Path, strings.NewReader(`{"revision":1,"name":"Newer soup"}`))
			if err != nil {
				t.Error(err)
				return
			}
			competing.Header.Set("Content-Type", "application/json")
			response, err := http.DefaultClient.Do(competing)
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = io.Copy(io.Discard, response.Body)
			response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Errorf("competing save answered %s", response.Status)
			}
		}
		proxy.ServeHTTP(w, r)
	}))
	defer server.Close()

	problem := testsupport.RunJSON(t, server.URL, `{"name":"Stale soup"}`, "recipes", "edit", id, "--revision", "1").Fails(t, 1, "revision_conflict")
	if problem.Details["id"] != float64(recipe.ID) || problem.Details["expectedRevision"] != float64(1) {
		t.Errorf("details = %v", problem.Details)
	}
	readBack := testsupport.Run(t, ziva.BaseURL, "recipes", "get", id).Object(t)
	if readBack["name"] != "Newer soup" || readBack["revision"] != float64(2) {
		t.Errorf("read back %v after the racing edit, want the newer recipe at revision 2", readBack)
	}
}

func decodeObject(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatalf("decoding %q: %v", data, err)
	}
	return object
}
