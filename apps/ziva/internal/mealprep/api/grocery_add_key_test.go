package api_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2/humatest"
)

// An item the device added names it by its add key until the device learns its
// id: edits, removals and moves accept the add key wherever an item id goes,
// once that add is applied. Items a plan add brought in are named by the key
// sent with each of them.
func TestGroceryAddKeyNamesItsItemHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	one := 1.0
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{
		{ID: 1, Name: "Milk", Amount: &one, Unit: "l", Position: 0},
		{ID: 2, Name: "Bread", Position: 1},
	}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	decode := func(code int, body []byte, what string) app.GroceryList {
		t.Helper()
		if code != 200 {
			t.Fatalf("%s: %d %s", what, code, body)
		}
		var l app.GroceryList
		if err := json.Unmarshal(body, &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	post := func(path string, body map[string]any) app.GroceryList {
		t.Helper()
		got := a.Post(path, body)
		return decode(got.Code, got.Body.Bytes(), path)
	}
	shown := func(l app.GroceryList) string {
		out := []string{}
		for _, i := range l.Items {
			amount := ""
			if i.Amount != nil {
				amount = fmt.Sprint(*i.Amount) + i.Unit + " "
			}
			out = append(out, amount+i.Name)
		}
		return strings.Join(out, ", ")
	}

	post("/grocery-lists/1/items", map[string]any{"text": "2l juice", "key": "a1"})
	added := post("/grocery-lists/1/plan-items", map[string]any{"key": "p1", "items": []map[string]any{
		{"name": "Apples", "amount": 3, "shares": []map[string]any{{"recipeName": "Pie", "planName": "Week", "amount": 3}}, "key": "p1:-5"},
	}})
	if shown(added) != "2l juice, 1l Milk, Bread, 3 Apples" {
		t.Fatalf("added: %q", shown(added))
	}
	// A read names the add keys behind each item.
	if i := slices.IndexFunc(added.Items, func(i app.GroceryItem) bool { return i.Name == "juice" }); !slices.Equal(added.Items[i].AddKeys, []string{"a1"}) {
		t.Fatalf("add keys of juice: %v", added.Items[i].AddKeys)
	}

	// An edit by add key, here of the typed text, parsed as quick add parses it.
	edited := post("/grocery-lists/1/item-changes", map[string]any{"key": "e1", "addKey": "a1", "text": "3l orange juice"})
	if shown(edited) != "3l orange juice, 1l Milk, Bread, 3 Apples" {
		t.Fatalf("text edit by add key: %q", shown(edited))
	}
	// A plan item is edited by the key sent with it.
	if l := post("/grocery-lists/1/item-changes", map[string]any{"key": "e2", "addKey": "p1:-5", "name": "Green apples"}); shown(l) != "3l orange juice, 1l Milk, Bread, 3 Green apples" {
		t.Fatalf("edit of a plan item by its key: %q", shown(l))
	}
	// An add key that names no item is skipped, like a missing id.
	if l := post("/grocery-lists/1/item-changes", map[string]any{"key": "e3", "addKey": "nothing", "name": "Ghost"}); shown(l) != "3l orange juice, 1l Milk, Bread, 3 Green apples" {
		t.Fatalf("unknown add key: %q", shown(l))
	}

	// A move by add key, after an item named by add key.
	moved := post("/grocery-lists/1/moves", map[string]any{"key": "m1", "items": []map[string]any{{"addKey": "a1"}, {"id": 2}}, "place": "after", "afterAddKey": "p1:-5"})
	if shown(moved) != "1l Milk, 3 Green apples, 3l orange juice, Bread" {
		t.Fatalf("move by add key: %q", shown(moved))
	}
	// An item id moved after an item named by add key.
	if l := post("/grocery-lists/1/moves", map[string]any{"key": "m2", "items": []map[string]any{{"id": 1}}, "place": "after", "afterAddKey": "a1"}); shown(l) != "3 Green apples, 3l orange juice, 1l Milk, Bread" {
		t.Fatalf("move after an add key: %q", shown(l))
	}
	// An anchor add key that names no item leaves the block where its earliest item is.
	if l := post("/grocery-lists/1/moves", map[string]any{"key": "m3", "items": []map[string]any{{"id": 2}}, "place": "after", "afterAddKey": "nothing"}); shown(l) != "3 Green apples, 3l orange juice, 1l Milk, Bread" {
		t.Fatalf("missing add key anchor: %q", shown(l))
	}

	// A removal by add key; the path's item id is then ignored.
	got := a.Delete("/grocery-lists/1/items/0?key=r1&addKey=a1")
	var removal app.GroceryRemoval
	if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &removal) != nil {
		t.Fatalf("removal by add key: %d %s", got.Code, got.Body)
	}
	if shown(removal.List) != "3 Green apples, 1l Milk, Bread" {
		t.Fatalf("removal by add key: %q", shown(removal.List))
	}
	// Undo brings the item back, still named by its add key.
	restored := post("/grocery-lists/1/undo", map[string]any{"token": removal.UndoToken})
	if l := post("/grocery-lists/1/item-changes", map[string]any{"key": "e4", "addKey": "a1", "amount": 4}); shown(l) != "3 Green apples, 4l orange juice, 1l Milk, Bread" {
		t.Fatalf("edit after undo: %q (restored %q)", shown(l), shown(restored))
	}
}
