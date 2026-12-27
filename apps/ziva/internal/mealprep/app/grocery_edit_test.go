package app_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestEditingMergedItemScalesEveryEntryAndShareThenRemerges(t *testing.T) {
	amount := func(n float64) *float64 { return &n }
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: []app.GroceryEntry{
		{ID: 1, Name: "Milk", Amount: amount(100), Unit: "ml", Position: 4, Shares: []app.GroceryShare{{RecipeName: "Soup", PlanName: "Week", Amount: 100}}},
		{ID: 2, Name: "milk", Amount: amount(200), Unit: "ml", Position: 6, Checked: true, Shares: []app.GroceryShare{{RecipeName: "Cake", PlanName: "Week", Amount: 200}}},
		{ID: 3, Name: "Cream", Amount: amount(50), Unit: "ml", Position: 2},
	}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	cream := "Cream"
	got, err := lists.ChangeItem(context.Background(), 1, app.GroceryItemChange{Key: "k1", ItemID: 1, Name: &cream, Amount: amount(150)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || *got.Items[0].Amount != 200 || got.Items[0].ID != 1 || got.Items[0].Shares[0].Amount != 50 || got.Items[0].Shares[1].Amount != 100 || !got.Version.After(noon) {
		t.Fatalf("edited %+v", got)
	}
}

func TestRemovalUndoRestoresExactEntriesAndIsOneUse(t *testing.T) {
	amount := 300.0
	entries := []app.GroceryEntry{{ID: 1, Name: "Milk", Amount: &amount, Unit: "ml", Position: 7, Checked: true, Shares: []app.GroceryShare{{RecipeName: "Soup", PlanName: "Week", Amount: 300}}}, {ID: 2, Name: "milk", Unit: "ml", Position: 2, Checked: false}, {ID: 3, Name: "Soap", Position: 9}}
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: entries}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	removed, err := lists.RemoveItem(context.Background(), 1, app.GroceryItemRef{ID: 1}, "")
	if err != nil || len(removed.List.Items) != 1 {
		t.Fatalf("removed %+v %v", removed, err)
	}
	got, err := lists.UndoRemoval(context.Background(), 1, app.GroceryUndo{Token: removed.UndoToken})
	if err != nil || len(got.Items) != 2 || !reflect.DeepEqual(store.lists[1].Entries, entries) || !got.Version.After(removed.List.Version) {
		t.Fatalf("undo %+v %v entries %+v", got, err, store.lists[1].Entries)
	}
	if _, err = lists.UndoRemoval(context.Background(), 1, app.GroceryUndo{Token: removed.UndoToken}); err == nil {
		t.Fatal("undo reused")
	}
}

func TestEditRejectsInvalidAmountsWithoutChangingTheList(t *testing.T) {
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: []app.GroceryEntry{{ID: 1, Name: "Soap"}}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	for i, n := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		changed := "Changed"
		if _, err := lists.ChangeItem(context.Background(), 1, app.GroceryItemChange{Key: fmt.Sprintf("bad%d", i), ItemID: 1, Name: &changed, Amount: &n}); err == nil {
			t.Fatalf("accepted %v", n)
		}
	}
	got, _ := lists.Get(context.Background(), 1)
	if got.Items[0].Name != "Soap" || !got.Version.Equal(noon) {
		t.Fatalf("invalid edit changed list %+v", got)
	}
}

func TestQuickAddEntryIsOneItemAtTopEvenWithCommas(t *testing.T) {
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: []app.GroceryEntry{{ID: 1, Name: "Existing", Position: -3}}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	got, err := lists.AddItems(context.Background(), 1, app.GroceryAdd{Text: "500ml milk, semi-skimmed"})
	if err != nil || len(got.Items) != 2 || got.Items[0].Name != "milk, semi-skimmed" || *got.Items[0].Amount != 500 || got.Items[0].Unit != "ml" || got.Items[1].Name != "Existing" {
		t.Fatalf("added %+v %v", got, err)
	}
}

func TestAmountlessItemGetsAmountOnItsOldestEntry(t *testing.T) {
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: []app.GroceryEntry{{ID: 1, Name: "Soap", Position: 8}, {ID: 2, Name: "soap", Position: 1}}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	n := 2.5
	got, err := lists.ChangeItem(context.Background(), 1, app.GroceryItemChange{Key: "k1", ItemID: 1, Amount: &n})
	if err != nil || len(got.Items) != 1 || *got.Items[0].Amount != 2.5 || store.lists[1].Entries[0].Amount == nil || store.lists[1].Entries[1].Amount != nil {
		t.Fatalf("amountless edit %+v %v", got, err)
	}
}

func TestAddingAPlanAgainRestoresItsRemovedItemAsAFreshCopy(t *testing.T) {
	ctx := context.Background()
	rid := domain.RecipeID(1)
	source := newFakePlanStore(app.Plan{ID: 7, Name: "Week", Days: []app.PlanDay{{Meals: []app.PlanMeal{{RecipeID: &rid, Servings: 1}}}}})
	source.recipes = []domain.Recipe{{ID: rid, Name: "Soup", Servings: 1, Ingredients: []domain.Ingredient{{Name: "Carrots", Amount: 300, Unit: "g"}}}}
	plans := app.NewPlans(source, &fakeMealTypeStore{}, noTransactions{}, nil, strings.Compare, func() time.Time { return noon })
	lists := app.NewGroceryLists(&fakeGroceryStore{lists: map[int64]app.SavedGroceryList{}}, plans, nil, func() time.Time { return noon })
	pid := int64(7)
	created, err := lists.Create(ctx, "", &pid)
	if err != nil {
		t.Fatal(err)
	}
	removed, err := lists.RemoveItem(ctx, created.ID, app.GroceryItemRef{ID: created.Items[0].ID}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(removed.List.Items) != 0 {
		t.Fatal("item survived removal")
	}
	shown := app.GroceryPlanItems{Key: "p1", Items: []app.GroceryPlanItem{{Name: "Carrots", Amount: 300, Unit: "g", Shares: []app.GroceryShare{{RecipeName: "Soup", PlanName: "Week", Amount: 300}}}}}
	restored, err := lists.AddPlanItems(ctx, created.ID, shown)
	if err != nil || len(restored.Items) != 1 || *restored.Items[0].Amount != 300 || restored.Items[0].ID == created.Items[0].ID || restored.Items[0].Checked || restored.Items[0].Shares[0].RecipeName != "Soup" || !restored.Version.After(removed.List.Version) {
		t.Fatalf("added again %+v %v", restored, err)
	}
}

func TestRenamingWithoutChangingAmountPreservesExactShares(t *testing.T) {
	amount := 11.0
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk", Amount: &amount, Unit: "ml", Shares: []app.GroceryShare{{RecipeName: "Soup", Amount: 0.1}}}}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	cream := "Cream"
	got, err := lists.ChangeItem(context.Background(), 1, app.GroceryItemChange{Key: "k1", ItemID: 1, Name: &cream})
	if err != nil || got.Items[0].Shares[0].Amount != 0.1 {
		t.Fatalf("unchanged amount changed shares %+v %v", got, err)
	}
}

func newListWith(t *testing.T, entries ...app.GroceryEntry) (*app.GroceryLists, *fakeGroceryStore) {
	t.Helper()
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: entries}}}
	return app.NewGroceryLists(store, nil, nil, func() time.Time { return noon }), store
}

func itemNames(l app.GroceryList) []string {
	names := []string{}
	for _, item := range l.Items {
		names = append(names, item.Name)
	}
	return names
}

func TestPastedLinesBecomeOneItemEachInPastedOrderAtTop(t *testing.T) {
	lists, _ := newListWith(t, app.GroceryEntry{ID: 1, Name: "Existing", Position: -3})
	got, err := lists.AddItems(context.Background(), 1, app.GroceryAdd{Text: "500ml milk\n\n   \r\n3 eggs, beaten\nsalt, pepper\n1,5kg flour\n"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"milk", "eggs, beaten", "salt, pepper", "flour", "Existing"}; !reflect.DeepEqual(itemNames(got), want) {
		t.Fatalf("names %v, want %v", itemNames(got), want)
	}
	if flour := got.Items[3]; *flour.Amount != 1.5 || flour.Unit != "kg" {
		t.Fatalf("flour %+v", flour)
	}
	if eggs := got.Items[1]; *eggs.Amount != 3 || eggs.Unit != "" {
		t.Fatalf("eggs %+v", eggs)
	}
}

func TestPastedListMarkersAreRemovedAndMarkerOnlyLinesDropped(t *testing.T) {
	lists, _ := newListWith(t)
	text := "- dish soap\n* 2 onions\n• bread\n☐ rice\n☑ beans\n✓ tea\n[ ] jam\n[x] 500ml milk\n[X] butter\n1. 1 x carrot\n2) apples\n-\n[x]\n3.\n☐   \n-cheese\n1.5kg flour\n- [ ] honey\n2. [x] oats"
	got, err := lists.AddItems(context.Background(), 1, app.GroceryAdd{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"dish soap", "onions", "bread", "rice", "beans", "tea", "jam", "milk", "butter", "carrot", "apples", "cheese", "flour", "honey", "oats"}
	if !reflect.DeepEqual(itemNames(got), want) {
		t.Fatalf("names %v, want %v", itemNames(got), want)
	}
	for _, item := range got.Items {
		if item.Checked {
			t.Fatalf("checked-box line added checked: %+v", item)
		}
	}
	if onions := got.Items[1]; *onions.Amount != 2 {
		t.Fatalf("onions %+v", onions)
	}
	if carrot := got.Items[9]; *carrot.Amount != 1 || carrot.Unit != "" {
		t.Fatalf("carrot %+v", carrot)
	}
	if flour := got.Items[12]; *flour.Amount != 1.5 || flour.Unit != "kg" {
		t.Fatalf("a decimal amount read as numbering: %+v", flour)
	}
}

func TestPastedItemsCombineWithACheckedItemAndEachOtherUncheckingIt(t *testing.T) {
	amount := 500.0
	lists, _ := newListWith(t, app.GroceryEntry{ID: 1, Name: "Milk", Amount: &amount, Unit: "ml", Position: 0, Checked: true})
	got, err := lists.AddItems(context.Background(), 1, app.GroceryAdd{Text: "- 250ml milk\n- 2 onions\n- 1 x Onions"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"onions", "Milk"}; !reflect.DeepEqual(itemNames(got), want) {
		t.Fatalf("names %v, want %v", itemNames(got), want)
	}
	if onions := got.Items[0]; *onions.Amount != 3 {
		t.Fatalf("duplicates in one paste not combined: %+v", onions)
	}
	if milk := got.Items[1]; *milk.Amount != 750 || milk.Checked {
		t.Fatalf("milk %+v", milk)
	}
}

func TestPastingMoreThanFiftyItemsOrNoItemsAddsNothing(t *testing.T) {
	lists, store := newListWith(t)
	fifty := strings.Repeat("- soap\n\n", 50)
	if _, err := lists.AddItems(context.Background(), 1, app.GroceryAdd{Text: fifty + "[x]\n"}); err != nil {
		t.Fatalf("fifty items refused: %v", err)
	}
	before := len(store.lists[1].Entries)
	_, err := lists.AddItems(context.Background(), 1, app.GroceryAdd{Text: fifty + "- soap"})
	if !errors.Is(err, app.ErrTooManyGroceryItems) || !strings.Contains(err.Error(), "50") || len(store.lists[1].Entries) != before {
		t.Fatalf("51 items: %v, entries %d", err, len(store.lists[1].Entries))
	}
	if _, err := lists.AddItems(context.Background(), 1, app.GroceryAdd{Text: "\n - \n[ ]\n"}); !errors.Is(err, app.ErrInvalidGroceryItem) {
		t.Fatalf("empty paste: %v", err)
	}
}

func TestPreviewReadsPastedLinesWithWarningsAndSavesNothing(t *testing.T) {
	lists, store := newListWith(t, app.GroceryEntry{ID: 1, Name: "Existing"})
	before := store.lists[1]
	got, err := lists.PreviewItems(context.Background(), 1, "- 500ml milk\n\n[x] cups flour\n3.eggs\ndish soap")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("preview %+v", got)
	}
	if milk := got[0]; milk.Name != "milk" || *milk.Amount != 500 || milk.Unit != "ml" || len(milk.Warnings) != 0 {
		t.Fatalf("milk %+v", milk)
	}
	if flour := got[1]; flour.Name != "cups flour" || flour.Amount != nil || len(flour.Warnings) != 1 || flour.Warnings[0].Code != "unit_like_name" || flour.Warnings[0].Message == "" {
		t.Fatalf("flour %+v", flour)
	}
	if eggs := got[2]; eggs.Name != "3.eggs" || eggs.Amount != nil || len(eggs.Warnings) != 1 || eggs.Warnings[0].Code != "malformed_amount" {
		t.Fatalf("eggs %+v", eggs)
	}
	if soap := got[3]; soap.Name != "dish soap" || soap.Amount != nil || soap.Warnings == nil {
		t.Fatalf("soap %+v", soap)
	}
	if !reflect.DeepEqual(store.lists[1], before) {
		t.Fatalf("preview changed the list: %+v", store.lists[1])
	}
	if _, err := lists.PreviewItems(context.Background(), 1, strings.Repeat("soap\n", 51)); !errors.Is(err, app.ErrTooManyGroceryItems) {
		t.Fatalf("51 lines: %v", err)
	}
	if _, err := lists.PreviewItems(context.Background(), 2, "soap"); !errors.Is(err, app.ErrGroceryListNotFound) {
		t.Fatalf("unknown list: %v", err)
	}
}
