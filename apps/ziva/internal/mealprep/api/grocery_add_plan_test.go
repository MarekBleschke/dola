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

// A plan added on the device arrives as the items the device showed, with their
// recipe shares, and is stored as a plan add stores them (ADR 0003, ADR 0006).
func TestAddPlanItemsToGroceryListHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	checkedAt := changed.Add(-time.Hour)
	half := 0.5
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{
		{ID: 1, Name: "milk", Amount: &half, Unit: "l", Position: 0, Checked: true, CheckedAt: &checkedAt},
		{ID: 2, Name: "bread", Position: 1, Checked: true, CheckedAt: &checkedAt},
	}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	addPlanItems := func(body map[string]any) (int, app.GroceryList) {
		t.Helper()
		got := a.Post("/grocery-lists/1/plan-items", body)
		var l app.GroceryList
		if got.Code == 200 {
			if err := json.Unmarshal(got.Body.Bytes(), &l); err != nil {
				t.Fatal(err)
			}
		}
		return got.Code, l
	}
	describe := func(l app.GroceryList) string {
		out := []string{}
		for _, i := range l.Items {
			amount := "-"
			if i.Amount != nil {
				amount = fmt.Sprint(*i.Amount)
			}
			shares := []string{}
			for _, s := range i.Shares {
				shares = append(shares, fmt.Sprintf("%s/%s/%v", s.RecipeName, s.PlanName, s.Amount))
			}
			out = append(out, fmt.Sprintf("%s %s%s %v [%s]", i.Name, amount, i.Unit, i.Checked, strings.Join(shares, ",")))
		}
		return strings.Join(out, "; ")
	}
	shown := map[string]any{"key": "plan-7", "items": []map[string]any{
		{"name": "Milk", "amount": 1, "unit": "l", "shares": []map[string]any{{"recipeName": "Porridge", "planName": "Week 1", "amount": 1}}},
		{"name": "oats", "amount": 200, "unit": "g", "shares": []map[string]any{{"recipeName": "Porridge", "planName": "Week 1", "amount": 150}, {"recipeName": "Flapjack", "planName": "Week 1", "amount": 50}}},
	}}
	code, first := addPlanItems(shown)
	// Milk gains an amount, so it goes back to the items to buy; bread is untouched.
	want := "milk 1.5l false [Porridge/Week 1/1]; bread - true []; oats 200g false [Porridge/Week 1/150,Flapjack/Week 1/50]"
	if code != 200 || describe(first) != want || !first.Version.After(changed) {
		t.Fatalf("%d %q", code, describe(first))
	}
	// A lost reply sends it again: the key is applied once.
	if code, again := addPlanItems(shown); code != 200 || describe(again) != want || !again.Version.Equal(first.Version) {
		t.Fatalf("again: %d %q", code, describe(again))
	}
	// An item checked on the device while the add waited arrives checked, and a
	// repeat carries a check made after an earlier send.
	checked := map[string]any{"key": "plan-8", "items": []map[string]any{
		{"name": "jam", "amount": 1, "unit": "jar", "checked": true, "checkedAt": "2026-01-02T10:00:00Z", "shares": []map[string]any{{"recipeName": "Toast", "planName": "Week 2", "amount": 1}}},
		{"name": "butter", "amount": 250, "unit": "g", "shares": []map[string]any{{"recipeName": "Toast", "planName": "Week 2", "amount": 250}}},
	}}
	if code, l := addPlanItems(checked); code != 200 || !strings.Contains(describe(l), "jam 1jar true") || !strings.Contains(describe(l), "butter 250g false") {
		t.Fatalf("checked: %d %q", code, describe(l))
	}
	checked["items"].([]map[string]any)[1]["checked"] = true
	if code, l := addPlanItems(checked); code != 200 || !strings.Contains(describe(l), "butter 250g true") || strings.Count(describe(l), "butter") != 1 {
		t.Fatalf("checked later: %d %q", code, describe(l))
	}
	read := a.Get("/grocery-lists/1")
	if !strings.Contains(read.Body.String(), `"appliedKeys":["plan-7","plan-8"]`) {
		t.Fatalf("applied keys: %s", read.Body)
	}
	for _, invalid := range []map[string]any{
		{"key": "bad-1", "items": []map[string]any{{"name": " ", "amount": 1, "shares": []map[string]any{}}}},
		{"key": "bad-2", "items": []map[string]any{{"name": "salt", "amount": 0, "shares": []map[string]any{}}}},
		{"key": "bad-3", "items": []map[string]any{}},
	} {
		if code, _ := addPlanItems(invalid); code != 422 {
			t.Fatalf("%v: %d", invalid, code)
		}
	}
	if got := a.Post("/grocery-lists/2/plan-items", shown); got.Code != 404 {
		t.Fatalf("missing list: %d", got.Code)
	}
}
