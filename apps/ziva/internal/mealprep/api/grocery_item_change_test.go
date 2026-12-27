package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2/humatest"
)

func TestGroceryItemChangeHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	one, two := 1.0, 2.0
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{
		{ID: 1, Name: "Milk", Amount: &one, Unit: "l", Position: 0},
		{ID: 2, Name: "Lemons", Amount: &two, Position: 1},
	}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	send := func(body map[string]any) (int, app.GroceryList) {
		t.Helper()
		got := a.Post("/grocery-lists/1/item-changes", body)
		var l app.GroceryList
		if got.Code == 200 {
			if err := json.Unmarshal(got.Body.Bytes(), &l); err != nil {
				t.Fatal(err)
			}
		}
		return got.Code, l
	}
	change := func(body map[string]any) app.GroceryList {
		t.Helper()
		code, l := send(body)
		if code != 200 {
			t.Fatalf("%v: %d", body, code)
		}
		return l
	}
	items := func(l app.GroceryList) string {
		out := []string{}
		for _, i := range l.Items {
			amount := "-"
			if i.Amount != nil {
				amount = fmt.Sprint(*i.Amount)
			}
			out = append(out, fmt.Sprintf("%s:%s%s", i.Name, amount, i.Unit))
		}
		return strings.Join(out, " ")
	}

	// Only the fields sent change: a rename keeps the amount and unit.
	renamed := change(map[string]any{"key": "e1", "itemId": 1, "name": "Oat milk"})
	if items(renamed) != "Oat milk:1l Lemons:2" {
		t.Fatalf("rename: %q", items(renamed))
	}
	// The same key again changes nothing, even with other fields.
	again := change(map[string]any{"key": "e1", "itemId": 1, "name": "Soy milk"})
	if items(again) != items(renamed) || !again.Version.Equal(renamed.Version) {
		t.Fatalf("repeated key: %q", items(again))
	}
	// An amount changed by another device survives a later change to the unit.
	if l := change(map[string]any{"key": "e1b", "itemId": 1, "amount": 2}); items(l) != "Oat milk:2l Lemons:2" {
		t.Fatalf("amount change: %q", items(l))
	}
	if l := change(map[string]any{"key": "e2", "itemId": 1, "unit": "carton"}); items(l) != "Oat milk:2carton Lemons:2" {
		t.Fatalf("unit change after another device changed the amount: %q", items(l))
	}
	// An empty unit clears it, and a hand-added item's amount can be cleared.
	if l := change(map[string]any{"key": "e3", "itemId": 2, "unit": "", "clearAmount": true}); items(l) != "Oat milk:2carton Lemons:-" {
		t.Fatalf("clearing: %q", items(l))
	}
	if l := change(map[string]any{"key": "e4", "itemId": 2, "amount": 3}); items(l) != "Oat milk:2carton Lemons:3" {
		t.Fatalf("amount: %q", items(l))
	}
	// A change of an item removed elsewhere is skipped, and the key is applied.
	before := change(map[string]any{"key": "e4", "itemId": 2, "amount": 3})
	skipped := change(map[string]any{"key": "e5", "itemId": 99, "name": "Ghost"})
	if items(skipped) != items(before) || !skipped.Version.Equal(before.Version) {
		t.Fatalf("missing item: %q", items(skipped))
	}
	// A change the server refuses is a 422 and is not applied.
	for _, body := range []map[string]any{
		{"key": "bad1", "itemId": 1, "name": "  "},
		{"key": "bad2", "itemId": 1, "amount": 0},
	} {
		if code, _ := send(body); code != 422 {
			t.Fatalf("%v: %d", body, code)
		}
	}
	if code, _ := send(map[string]any{"itemId": 1, "name": "No key"}); code != 422 {
		t.Fatalf("a change needs a key: %d", code)
	}
	read := a.Get("/grocery-lists/1")
	var keys struct {
		AppliedKeys []string `json:"appliedKeys"`
	}
	if err := json.Unmarshal(read.Body.Bytes(), &keys); err != nil || strings.Join(keys.AppliedKeys, " ") != "e1 e1b e2 e3 e4 e5" {
		t.Fatalf("applied keys: %s", read.Body)
	}
}
