package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

func recipeCount(t *testing.T, ziva *testsupport.Ziva) int {
	t.Helper()
	var rows []any
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/recipes", nil), &rows); err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

func TestACreateWhoseAnswerIsLostIsSentAgainAndSavedOnce(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	created := testsupport.RunJSON(t, ziva.LosingAnswers(t, 1), `{"name":"Dal"}`, "recipes", "create").Object(t)
	if created["name"] != "Dal" || recipeCount(t, ziva) != 1 {
		t.Errorf("created %v, and Ziva has %d recipes; want only Dal", created, recipeCount(t, ziva))
	}
}

func TestAnUnknownOutcomeCanBeRepeatedWithItsKey(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	problem := testsupport.RunJSON(t, ziva.LosingAnswers(t, 2), `{"name":"Dal"}`, "recipes", "create").Fails(t, 1, "outcome_unknown")
	key, _ := problem.Details["requestKey"].(string)
	if key == "" || !strings.Contains(problem.Fix, "--request-key "+key) {
		t.Fatalf("problem = %+v, want its request key in the details and the fix", problem)
	}

	created := testsupport.RunJSON(t, ziva.BaseURL, `{"name":"Dal"}`, "recipes", "create", "--request-key", key).Object(t)
	if created["name"] != "Dal" || recipeCount(t, ziva) != 1 {
		t.Errorf("the repeat returned %v, and Ziva has %d recipes; want only Dal", created, recipeCount(t, ziva))
	}

	reused := testsupport.RunJSON(t, ziva.BaseURL, `{"name":"Soup"}`, "recipes", "create", "--request-key", key).Fails(t, 1, "key_reused")
	if reused.Status != http.StatusConflict || reused.Details["requestKey"] != key {
		t.Errorf("problem = %+v, want status 409 and the key", reused)
	}
	ziva.Request(t, http.MethodDelete, fmt.Sprintf("/recipes/%v", created["id"]), nil)
	testsupport.RunJSON(t, ziva.BaseURL, `{"name":"Dal"}`, "recipes", "create", "--request-key", key).Fails(t, 1, "result_deleted")
	if got := recipeCount(t, ziva); got != 0 {
		t.Errorf("Ziva has %d recipes after the refusals, want none", got)
	}
}

func TestOnlyZivasOwnAnswerSettlesALostOne(t *testing.T) {
	for name, second := range map[string]http.HandlerFunc{
		"lost again":    func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"gateway error": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) },
		"not Ziva":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
		"Ziva failed": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"title":"Internal Server Error","status":500}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			var keys []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				keys = append(keys, r.Header.Get("Request-Key"))
				if len(keys) == 1 {
					panic(http.ErrAbortHandler)
				}
				second(w, r)
			}))
			defer server.Close()
			problem := testsupport.RunJSON(t, server.URL, `{"name":"Dal"}`, "recipes", "create").Fails(t, 1, "outcome_unknown")
			server.Close()
			if len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] || problem.Details["requestKey"] != keys[0] {
				t.Errorf("sent the keys %q and reported %v, want one key sent twice and reported", keys, problem.Details)
			}
		})
	}
}

func TestRecipesDuplicateCopiesIntoTheVariantGroupOnce(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	group := decodeObject(t, ziva.Request(t, http.MethodPost, "/variant-groups", map[string]any{"name": "Dals"}))
	original := decodeObject(t, ziva.Request(t, http.MethodPost, "/recipes", map[string]any{
		"name": "Dal", "servings": 4, "variantGroupId": group["id"],
		"ingredients": []map[string]any{{"amount": 200, "unit": "g", "name": "Red lentils"}},
	}))

	copied := testsupport.Run(t, ziva.LosingAnswers(t, 1), "recipes", "duplicate", fmt.Sprint(original["id"]), "--name", "Dal with spinach").Object(t)

	saved := decodeObject(t, ziva.Request(t, http.MethodGet, fmt.Sprintf("/recipes/%v", copied["id"]), nil))
	if !reflect.DeepEqual(copied, saved) || copied["id"] == original["id"] || saved["name"] != "Dal with spinach" ||
		saved["servings"] != float64(4) || !reflect.DeepEqual(saved["variantGroup"], original["variantGroup"]) ||
		!reflect.DeepEqual(saved["ingredients"], original["ingredients"]) {
		t.Errorf("returned %v and saved %v, want a copy of %v", copied, saved, original)
	}
	if got := recipeCount(t, ziva); got != 2 {
		t.Errorf("Ziva has %d recipes, want 2", got)
	}
}

func TestRecipesDuplicateRefusesARecipeInNoVariantGroup(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	recipe := ziva.CreateRecipe(t, "Dal")
	problem := testsupport.Run(t, ziva.BaseURL, "recipes", "duplicate", fmt.Sprint(recipe.ID), "--name", "Dal 2").Fails(t, 1, "conflict")
	if problem.Status != http.StatusConflict || !strings.Contains(problem.Message, "variant group") {
		t.Errorf("problem = %+v, want status 409 about the variant group", problem)
	}
	testsupport.Run(t, ziva.BaseURL, "recipes", "duplicate", "999", "--name", "Dal 2").Fails(t, 1, "not_found")
}
