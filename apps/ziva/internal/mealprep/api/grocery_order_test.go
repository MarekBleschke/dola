package api_test

import (
	"encoding/json"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2/humatest"
	"slices"
	"testing"
	"time"
)

func TestGroceryRelativeMoveHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{
		{ID: 1, Name: "A"}, {ID: 2, Name: "B", Position: 1}, {ID: 3, Name: "C", Position: 2, Checked: true}, {ID: 4, Name: "D", Position: 3}, {ID: 5, Name: "E", Position: 4},
	}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	move := func(body map[string]any) app.GroceryList {
		t.Helper()
		got := a.Post("/grocery-lists/1/moves", body)
		if got.Code != 200 {
			t.Fatalf("%v: %d %s", body, got.Code, got.Body)
		}
		var l app.GroceryList
		if err := json.Unmarshal(got.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	order := func(l app.GroceryList) string {
		out := ""
		for _, i := range l.Items {
			out += i.Name
		}
		return out
	}

	after := move(map[string]any{"key": "m1", "ids": []int64{4}, "place": "after", "after": 1})
	if order(after) != "ADBCE" || !after.Version.After(changed) {
		t.Fatalf("after an item: %s", order(after))
	}
	// The moved items land in the order the device gave; every other item keeps its place.
	if got := order(move(map[string]any{"key": "m2", "ids": []int64{5, 2}, "place": "top"})); got != "EBADC" {
		t.Fatalf("top: %s", got)
	}
	if got := order(move(map[string]any{"key": "m3", "ids": []int64{1}, "place": "bottom"})); got != "EBDCA" {
		t.Fatalf("bottom: %s", got)
	}
	// An item removed elsewhere is skipped.
	if got := order(move(map[string]any{"key": "m4", "ids": []int64{99, 3}, "place": "top"})); got != "CEBDA" {
		t.Fatalf("missing moved item: %s", got)
	}
	// An anchor removed elsewhere: the block gathers where its earliest item is.
	if got := order(move(map[string]any{"key": "m5", "ids": []int64{2, 1}, "place": "after", "after": 99})); got != "CEBAD" {
		t.Fatalf("missing anchor: %s", got)
	}
	// Placed after one of its own items, the block goes after the nearest other item above it.
	if got := order(move(map[string]any{"key": "m6", "ids": []int64{1, 2}, "place": "after", "after": 1})); got != "CEABD" {
		t.Fatalf("after its own item: %s", got)
	}
	// A key already applied changes nothing, even if the list changed since.
	before := move(map[string]any{"key": "m7", "ids": []int64{4}, "place": "top"})
	again := move(map[string]any{"key": "m1", "ids": []int64{4}, "place": "after", "after": 1})
	if order(again) != "DCEAB" || !again.Version.Equal(before.Version) {
		t.Fatalf("repeating a key: %s", order(again))
	}
	var keys struct {
		AppliedKeys []string `json:"appliedKeys"`
	}
	if err := json.Unmarshal(a.Get("/grocery-lists/1").Body.Bytes(), &keys); err != nil || !slices.Contains(keys.AppliedKeys, "m1") {
		t.Fatalf("applied keys on a read: %v", keys)
	}
	if got := a.Post("/grocery-lists/1/moves", map[string]any{"key": "m8", "ids": []int64{4}, "place": "after"}); got.Code != 422 {
		t.Fatalf("after with no item: %d %s", got.Code, got.Body)
	}
	if got := a.Post("/grocery-lists/2/moves", map[string]any{"key": "m9", "ids": []int64{4}, "place": "top"}); got.Code != 404 {
		t.Fatalf("missing list: %d %s", got.Code, got.Body)
	}
}
