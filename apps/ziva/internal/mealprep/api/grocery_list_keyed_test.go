package api_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2/humatest"
)

func TestGroceryListRenameWithKeyHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk"}}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	rename := func(body map[string]any) app.GroceryList {
		t.Helper()
		got := a.Patch("/grocery-lists/1", body)
		if got.Code != 200 {
			t.Fatalf("%v: %d %s", body, got.Code, got.Body)
		}
		var l app.GroceryList
		if err := json.Unmarshal(got.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	first := rename(map[string]any{"name": "Trip", "key": "r1"})
	if first.Name != "Trip" || len(first.Items) != 1 {
		t.Fatalf("keyed rename: %+v", first)
	}
	// The Mac renames the list afterwards; the device sends its rename again
	// because the reply was lost. It was applied once, so the later name stays.
	rename(map[string]any{"name": "Home"})
	again := rename(map[string]any{"name": "Trip", "key": "r1"})
	if again.Name != "Home" {
		t.Fatalf("a keyed rename sent again: %q", again.Name)
	}
	if got := a.Patch("/grocery-lists/1", map[string]any{"name": " ", "key": "r2"}); got.Code != 422 {
		t.Fatalf("a blank keyed rename: %d %s", got.Code, got.Body)
	}
	if got := a.Patch("/grocery-lists/2", map[string]any{"name": "Trip", "key": "r3"}); got.Code != 404 {
		t.Fatalf("renaming a missing list: %d %s", got.Code, got.Body)
	}
}

func TestGroceryListDeleteWithKeyHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	if got := a.Delete("/grocery-lists/1?key=d1"); got.Code != 204 {
		t.Fatalf("keyed delete: %d %s", got.Code, got.Body)
	}
	if got := a.Get("/grocery-lists/1"); got.Code != 404 {
		t.Fatalf("read after delete: %d %s", got.Code, got.Body)
	}
	// Sending the delete again, after a lost reply, is the same as sending it once.
	if got := a.Delete("/grocery-lists/1?key=d1"); got.Code != 204 {
		t.Fatalf("keyed delete sent again: %d %s", got.Code, got.Body)
	}
	// Deleting a list that is already gone succeeds.
	if got := a.Delete("/grocery-lists/7?key=d2"); got.Code != 204 {
		t.Fatalf("keyed delete of a missing list: %d %s", got.Code, got.Body)
	}
	// Without a key, a missing list is still reported.
	if got := a.Delete("/grocery-lists/7"); got.Code != 404 {
		t.Fatalf("delete of a missing list without a key: %d %s", got.Code, got.Body)
	}
}

func TestGroceryListCreatedWithKeyHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Other", Version: changed})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	read := func(method, path string, body ...any) app.GroceryList {
		t.Helper()
		got := a.Do(method, path, body...)
		if got.Code != 200 && got.Code != 201 {
			t.Fatalf("%s %s: %d %s", method, path, got.Code, got.Body)
		}
		var l app.GroceryList
		if err := json.Unmarshal(got.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	created := read("POST", "/grocery-lists", map[string]any{"name": "Trip", "key": "list-k1"})
	if created.Name != "Trip" || created.Key != "list-k1" || created.ID == 1 {
		t.Fatalf("keyed create: %+v", created)
	}
	// The reply was lost and the device creates it again: the same list comes back.
	again := read("POST", "/grocery-lists", map[string]any{"name": "Trip", "key": "list-k1"})
	if again.ID != created.ID {
		t.Fatalf("keyed create sent again made another list: %d and %d", created.ID, again.ID)
	}
	var summaries []app.GroceryListSummary
	if err := json.Unmarshal(a.Get("/grocery-lists").Body.Bytes(), &summaries); err != nil || len(summaries) != 2 {
		t.Fatalf("lists after creating twice: %v %+v", err, summaries)
	}
	// The changes behind it are addressed by the list key and reach that list.
	read("POST", "/grocery-lists/list-k1/items", map[string]any{"text": "Milk", "key": "a1"})
	milk := read("GET", "/grocery-lists/list-k1").Items[0].ID
	read("PUT", "/grocery-lists/list-k1/checks", map[string]any{"checks": []map[string]any{{"id": milk, "checked": true}}})
	read("PATCH", "/grocery-lists/list-k1", map[string]any{"name": "Holiday", "key": "r1"})
	byID := read("GET", fmt.Sprintf("/grocery-lists/%d", created.ID))
	if byID.Name != "Holiday" || len(byID.Items) != 1 || byID.Items[0].Name != "Milk" || !byID.Items[0].Checked {
		t.Fatalf("list after changes addressed by its key: %+v", byID)
	}
	if other := read("GET", "/grocery-lists/1"); len(other.Items) != 0 || other.Name != "Other" {
		t.Fatalf("another list changed: %+v", other)
	}
	if got := a.Get("/grocery-lists/list-unknown"); got.Code != 404 {
		t.Fatalf("an unknown list key: %d %s", got.Code, got.Body)
	}
	// A keyed delete by the list key succeeds, and again once the list is gone.
	for range 2 {
		if got := a.Delete("/grocery-lists/list-k1?key=d1"); got.Code != 204 {
			t.Fatalf("keyed delete by list key: %d %s", got.Code, got.Body)
		}
	}
	if got := a.Get(fmt.Sprintf("/grocery-lists/%d", created.ID)); got.Code != 404 {
		t.Fatalf("read after delete by list key: %d %s", got.Code, got.Body)
	}
}
