package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"
)

// serveRememberingOats serves meal prep with Oats linked from a saved recipe,
// so that the name has a remembered link.
func serveRememberingOats(t *testing.T) humatest.TestAPI {
	t.Helper()
	testAPI := serveMealPrepWithCatalog(t)
	if created := testAPI.Post("/foods", oatsDraft); created.Code != http.StatusCreated {
		t.Fatalf("create food = %d %s", created.Code, created.Body)
	}
	if created := testAPI.Post("/recipes", map[string]any{
		"name":        "Porridge",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats", "foodId": 1}},
	}); created.Code != http.StatusCreated {
		t.Fatalf("create porridge = %d %s", created.Code, created.Body)
	}
	return testAPI
}

// Don't count leaves an ingredient unlinked, even when its name has a
// remembered link that would otherwise link it on save.
func TestAnUncountedIngredientStaysUnlinkedDespiteARememberedLink(t *testing.T) {
	testAPI := serveRememberingOats(t)

	created := testAPI.Post("/recipes", map[string]any{
		"name":        "Granola",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats", "uncounted": true}},
	})

	want := `"ingredients":[{"amount":60,"unit":"g","name":"Oats","counted":false}]`
	if got := created.Body.String(); created.Code != http.StatusCreated || !strings.Contains(got, want) {
		t.Errorf("create = %d %s, want it to contain %s", created.Code, got, want)
	}
}

// Added in an edit, an ingredient given Don't count stays unlinked too.
func TestAnUncountedIngredientAddedInAnEditStaysUnlinked(t *testing.T) {
	testAPI := serveRememberingOats(t)
	if created := testAPI.Post("/recipes", map[string]any{"name": "Granola"}); created.Code != http.StatusCreated {
		t.Fatalf("create granola = %d %s", created.Code, created.Body)
	}

	updated := testAPI.Put("/recipes/2", map[string]any{
		"revision":    1,
		"name":        "Granola",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats", "uncounted": true}},
	})

	want := `"ingredients":[{"amount":60,"unit":"g","name":"Oats","counted":false}]`
	if got := updated.Body.String(); updated.Code != http.StatusOK || !strings.Contains(got, want) {
		t.Errorf("update = %d %s, want it to contain %s", updated.Code, got, want)
	}
}

func TestAnUncountedIngredientNamesNoFood(t *testing.T) {
	testAPI := newLinkingAPI(t, knownFoods{oatFood.ID: oatFood})

	refused := testAPI.Post("/recipes", map[string]any{
		"name":        "Porridge",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats", "foodId": 3, "uncounted": true}},
	})

	want := `"location":"ingredients[0].foodId"`
	if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), want) {
		t.Errorf("create = %d %s, want it to contain %s", refused.Code, refused.Body, want)
	}
}
