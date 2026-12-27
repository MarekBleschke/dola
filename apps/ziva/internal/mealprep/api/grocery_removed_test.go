package api_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2/humatest"
)

// The device sends its grocery changes through keyed operations, so the
// unkeyed ones are not offered and are not in the contract.
func TestUnkeyedGroceryOperationsAreNotOffered(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk"}}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	paths := a.OpenAPI().Paths
	for _, op := range []struct {
		method, path string
		body         any
		offered      func() bool
	}{
		{http.MethodPatch, "/grocery-lists/1/items/1", map[string]any{"name": "Cream"}, func() bool { return paths["/grocery-lists/{id}/items/{itemId}"].Patch != nil }},
		{http.MethodPut, "/grocery-lists/1/order", map[string]any{"ids": []int64{1}}, func() bool { return paths["/grocery-lists/{id}/order"] != nil }},
		{http.MethodPost, "/recipes/7/grocery-lists", map[string]any{"servings": 1}, func() bool { return paths["/recipes/{id}/grocery-lists"] != nil }},
	} {
		if op.offered() {
			t.Errorf("%s %s is in the OpenAPI document", op.method, op.path)
		}
		got := a.Do(op.method, op.path, op.body)
		if got.Code != 404 && got.Code != 405 {
			t.Errorf("%s %s answered %d", op.method, op.path, got.Code)
		}
	}
	// An add by ID is offered only with its key.
	for path, body := range map[string]map[string]any{
		"/grocery-lists/1/plans":   {"planId": 7},
		"/grocery-lists/1/recipes": {"recipeId": 7, "servings": 1},
	} {
		if got := a.Post(path, body); got.Code != 422 {
			t.Errorf("POST %s without a key answered %d", path, got.Code)
		}
	}
}
