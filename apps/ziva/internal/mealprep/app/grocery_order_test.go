package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

func TestMovingAMergedItemMovesEveryEntryOfItAtomically(t *testing.T) {
	ctx := context.Background()
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk", Position: 0}, {ID: 2, Name: "milk", Position: 1}, {ID: 3, Name: "Bread", Position: 2, Checked: true}}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	got, err := lists.Move(ctx, 1, app.GroceryMove{Key: "m1", IDs: []int64{3}, Place: "top"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Items[0].ID != 3 || got.Items[1].ID != 1 || !got.Items[0].Checked || !got.Version.After(noon) {
		t.Fatalf("moved %+v", got)
	}
	if store.lists[1].Entries[0].Position != 1 || store.lists[1].Entries[1].Position != 1 {
		t.Fatalf("merged entries not moved %+v", store.lists[1])
	}
}
