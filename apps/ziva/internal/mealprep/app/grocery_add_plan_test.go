package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

func TestAddingPlanItemsMergesWithCheckedHandAddedItemAndRepeatsFreshCopies(t *testing.T) {
	ctx := context.Background()
	amount := 50.0
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Name: "Shop", Version: noon, Entries: []app.GroceryEntry{{ID: 1, Name: "CARROTS", Unit: "g", Position: 9, Checked: true}, {ID: 2, Name: "carrots", Amount: &amount, Unit: "g", Position: 4, Checked: true}}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	shown := func(key string) app.GroceryPlanItems {
		return app.GroceryPlanItems{Key: key, Items: []app.GroceryPlanItem{{Name: "Carrots", Amount: 300, Unit: "g", Shares: []app.GroceryShare{{RecipeName: "Soup", PlanName: "Lunch plan", Amount: 300}}}}}
	}
	got, err := lists.AddPlanItems(ctx, 1, shown("p1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("items %+v", got.Items)
	}
	item := got.Items[0]
	if item.ID != 1 || item.Position != 9 || item.Checked || *item.Amount != 350 || !got.Version.After(noon) || got.Name != "Shop" || len(item.Shares) != 1 || item.Shares[0].PlanName != "Lunch plan" {
		t.Fatalf("added %+v", got)
	}
	firstVersion := got.Version
	got, err = lists.AddPlanItems(ctx, 1, shown("p2"))
	if err != nil {
		t.Fatal(err)
	}
	if *got.Items[0].Amount != 650 || len(got.Items[0].Shares) != 2 || !got.Version.After(firstVersion) {
		t.Fatalf("re-added %+v", got)
	}
}
