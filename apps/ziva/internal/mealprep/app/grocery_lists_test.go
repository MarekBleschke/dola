package app_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

type fakeGroceryStore struct {
	lists   map[int64]app.SavedGroceryList
	nextID  int64
	applied map[string]bool
}

func (f *fakeGroceryStore) CreateGroceryList(_ context.Context, l app.SavedGroceryList) (app.SavedGroceryList, error) {
	l.ID = int64(len(f.lists) + 1)
	for i := range l.Entries {
		if f.nextID < 1 {
			f.nextID = 1
		}
		l.Entries[i].ID = f.nextID
		f.nextID++
	}
	f.lists[l.ID] = l
	return l, nil
}
func (f *fakeGroceryStore) GroceryListIDByKey(_ context.Context, key string) (int64, error) {
	for id, l := range f.lists {
		if key != "" && l.Key == key {
			return id, nil
		}
	}
	return 0, app.ErrGroceryListNotFound
}
func (f *fakeGroceryStore) GetGroceryList(_ context.Context, id int64) (app.SavedGroceryList, error) {
	l, ok := f.lists[id]
	if !ok {
		return l, app.ErrGroceryListNotFound
	}
	return l, nil
}
func (f *fakeGroceryStore) ListGroceryLists(context.Context) ([]app.SavedGroceryList, error) {
	ls := []app.SavedGroceryList{}
	for _, l := range f.lists {
		ls = append(ls, l)
	}
	return ls, nil
}
func (f *fakeGroceryStore) UpdateGroceryList(_ context.Context, id int64, change func(*app.SavedGroceryList) error) (app.SavedGroceryList, error) {
	l, ok := f.lists[id]
	if !ok {
		return l, app.ErrGroceryListNotFound
	}
	l.Entries = append([]app.GroceryEntry(nil), l.Entries...)
	next := int64(1)
	for _, saved := range f.lists {
		for _, e := range saved.Entries {
			if e.ID >= next {
				next = e.ID + 1
			}
		}
	}
	if f.nextID > next {
		next = f.nextID
	}
	for i := range l.Entries {
		l.Entries[i].Shares = append([]app.GroceryShare(nil), l.Entries[i].Shares...)
		if l.Entries[i].Amount != nil {
			n := *l.Entries[i].Amount
			l.Entries[i].Amount = &n
		}
	}
	if err := change(&l); err != nil {
		return f.lists[id], err
	}
	for i := range l.Entries {
		if l.Entries[i].ID == 0 {
			l.Entries[i].ID = next
			next++
		}
	}
	f.nextID = next
	f.lists[id] = l
	return l, nil
}
func (f *fakeGroceryStore) UpdateGroceryListOnce(ctx context.Context, id int64, key string, change, repeat func(*app.SavedGroceryList) error) (app.SavedGroceryList, error) {
	applied := fmt.Sprint(id, "/", key)
	if _, ok := f.lists[id]; ok && f.applied[applied] {
		if repeat == nil {
			return f.lists[id], nil
		}
		return f.UpdateGroceryList(ctx, id, repeat)
	}
	l, err := f.UpdateGroceryList(ctx, id, change)
	if err == nil {
		if f.applied == nil {
			f.applied = map[string]bool{}
		}
		f.applied[applied] = true
	}
	return l, err
}
func (f *fakeGroceryStore) DeleteGroceryList(_ context.Context, id int64) error {
	delete(f.lists, id)
	return nil
}

func TestShopperCanCreateRenameAndDeleteAnEmptyList(t *testing.T) {
	ctx := context.Background()
	at := noon
	lists := app.NewGroceryLists(&fakeGroceryStore{lists: map[int64]app.SavedGroceryList{}}, nil, nil, func() time.Time { return at })
	l, err := lists.Create(ctx, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "Groceries" || len(l.Items) != 0 || !l.Version.Equal(noon) {
		t.Fatalf("created %+v", l)
	}
	at = at.Add(time.Second)
	l, err = lists.Rename(ctx, l.ID, "  Sunday shop  ")
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "Sunday shop" || !l.Version.Equal(at) {
		t.Fatalf("renamed %+v", l)
	}
	if _, err = lists.Rename(ctx, l.ID, " "); err == nil {
		t.Fatal("blank name accepted")
	}
	summaries, err := lists.List(ctx)
	if err != nil || len(summaries) != 1 || summaries[0].Name != "Sunday shop" {
		t.Fatalf("summaries %+v %v", summaries, err)
	}
	if err = lists.Delete(ctx, l.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = lists.Get(ctx, l.ID); err != app.ErrGroceryListNotFound {
		t.Fatalf("deleted list: %v", err)
	}
}

func TestListCopiesThePlanAndSurvivesSourceChanges(t *testing.T) {
	ctx := context.Background()
	id := int64(1)
	rid := domain.RecipeID(1)
	source := newFakePlanStore(app.Plan{ID: id, Name: "Week", Days: []app.PlanDay{{Meals: []app.PlanMeal{{RecipeID: &rid, Servings: 2}}}}})
	source.recipes = []domain.Recipe{{ID: rid, Name: "Soup", Servings: 2, Ingredients: []domain.Ingredient{{Name: "Carrots", Amount: 300, Unit: "g"}}}}
	plans := app.NewPlans(source, &fakeMealTypeStore{}, noTransactions{}, nil, strings.Compare, func() time.Time { return noon })
	lists := app.NewGroceryLists(&fakeGroceryStore{lists: map[int64]app.SavedGroceryList{}}, plans, nil, func() time.Time { return noon })
	l, err := lists.Create(ctx, "", &id)
	if err != nil {
		t.Fatal(err)
	}
	source.recipes = nil
	delete(source.plans, id)
	got, err := lists.Get(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Week" || len(got.Items) != 1 {
		t.Fatalf("snapshot %+v", got)
	}
	item := got.Items[0]
	if item.Amount == nil || *item.Amount != 300 || item.Name != "carrots" || len(item.Shares) != 1 || item.Shares[0].RecipeName != "Soup" || item.Shares[0].PlanName != "Week" || item.Shares[0].Amount != 300 {
		t.Fatalf("copied item %+v", item)
	}
}

func TestReadMergesEntriesByNameAndUnitWithOldestIdentityAndAllChecks(t *testing.T) {
	amount := func(n float64) *float64 { return &n }
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Name: "Shop", Entries: []app.GroceryEntry{
		{ID: 4, Name: "MILK", Amount: amount(200), Unit: "ml", Position: 0, Checked: false, Shares: []app.GroceryShare{{RecipeName: "Soup", PlanName: "Week", Amount: 200}}},
		{ID: 2, Name: "Milk", Amount: amount(500), Unit: "ml", Position: 9, Checked: true},
		{ID: 3, Name: "milk", Amount: amount(2), Unit: "l", Position: 1, Checked: true},
		{ID: 5, Name: "Soap", Position: 2, Checked: true},
		{ID: 6, Name: "soap", Position: 3, Checked: true},
	}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	l, err := lists.Get(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Items) != 3 {
		t.Fatalf("items %+v", l.Items)
	}
	milk := l.Items[2]
	if milk.ID != 2 || milk.Position != 9 || milk.Name != "Milk" || milk.Amount == nil || *milk.Amount != 700 || milk.Checked || len(milk.Shares) != 1 {
		t.Fatalf("merged milk %+v", milk)
	}
	if l.Items[1].Amount != nil || !l.Items[1].Checked {
		t.Fatalf("amountless soap %+v", l.Items[1])
	}
	summary, err := lists.List(context.Background())
	if err != nil || summary[0].ItemCount != 3 || summary[0].ItemsToBuy != 1 {
		t.Fatalf("summary %+v %v", summary, err)
	}
}

func TestChecksApplyToAllEntriesEvenWhenTheListChangedSince(t *testing.T) {
	ctx := context.Background()
	store := &fakeGroceryStore{lists: map[int64]app.SavedGroceryList{1: {ID: 1, Version: noon, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk"}, {ID: 2, Name: "milk"}, {ID: 3, Name: "Soap"}}}}}
	lists := app.NewGroceryLists(store, nil, nil, func() time.Time { return noon })
	checked, err := lists.SetChecks(ctx, 1, []app.GroceryCheck{{ID: 1, Checked: true}, {ID: 3, Checked: true}})
	if err != nil || !checked.Items[0].Checked || !checked.Version.After(noon) {
		t.Fatalf("check: %+v %v", checked, err)
	}
	if !store.lists[1].Entries[1].Checked || !checked.Items[1].Checked {
		t.Fatal("merged entry left unchecked")
	}
	// The list changed since the device last read it; its checks still apply, and
	// an id removed elsewhere is skipped.
	stale, err := lists.SetChecks(ctx, 1, []app.GroceryCheck{{ID: 1, Checked: false}, {ID: 3, Checked: false}, {ID: 99, Checked: true}})
	if err != nil || stale.Items[0].Checked || stale.Items[1].Checked || !stale.Version.After(checked.Version) {
		t.Fatalf("stale checks: %+v %v", stale, err)
	}
	if len(stale.Items) != 2 {
		t.Fatalf("unknown id added an item: %+v", stale.Items)
	}
	summaries, _ := lists.List(ctx)
	if summaries[0].ItemsToBuy != 2 {
		t.Fatalf("counts: %+v", summaries)
	}
}
