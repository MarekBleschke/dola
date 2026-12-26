package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

func TestDeletingAListCascadesItsEntriesAndShares(t *testing.T) {
	db := open(t)
	s := store.NewGroceryLists(db)
	ctx := context.Background()
	amount := 300.0
	l, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Name: "Shop", CreatedAt: moment, Version: moment, Entries: []app.GroceryEntry{{Name: "carrots", Amount: &amount, Unit: "g", Shares: []app.GroceryShare{{RecipeName: "Soup", PlanName: "Week", Amount: 300}}}}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetGroceryList(ctx, l.ID)
	if err != nil || len(got.Entries) != 1 || len(got.Entries[0].Shares) != 1 {
		t.Fatalf("list %+v %v", got, err)
	}
	if err = s.DeleteGroceryList(ctx, l.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetGroceryList(ctx, l.ID); !errors.Is(err, app.ErrGroceryListNotFound) {
		t.Fatalf("read after delete: %v", err)
	}
	// Cascade is the one SQL-specific guarantee the app's fake cannot establish.
	for _, table := range []string{"mealprep_grocery_entries", "mealprep_grocery_shares"} {
		var n int
		if err = db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s retains %d rows: %v", table, n, err)
		}
	}
}

func TestAListKeyCreatesOneListThatItNames(t *testing.T) {
	s := store.NewGroceryLists(open(t))
	ctx := context.Background()
	for range 2 {
		if _, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Name: "Plain", CreatedAt: moment, Version: moment}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Key: "k1", Name: "Trip", CreatedAt: moment, Version: moment})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Key: "k1", Name: "Trip", CreatedAt: moment, Version: moment})
	if err != nil || again.ID != first.ID || again.Key != "k1" {
		t.Fatalf("created again under the same key: %+v %v, first %+v", again, err, first)
	}
	if ls, _ := s.ListGroceryLists(ctx); len(ls) != 3 {
		t.Fatalf("lists: %+v", ls)
	}
	if id, err := s.GroceryListIDByKey(ctx, "k1"); err != nil || id != first.ID {
		t.Fatalf("id by key: %d %v", id, err)
	}
	if _, err := s.GroceryListIDByKey(ctx, "k2"); !errors.Is(err, app.ErrGroceryListNotFound) {
		t.Fatalf("an unknown key: %v", err)
	}
}

func TestAKeyIsAppliedOncePerListAndRemovedWithIt(t *testing.T) {
	db := open(t)
	s := store.NewGroceryLists(db)
	ctx := context.Background()
	shop, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Name: "Shop", CreatedAt: moment, Version: moment})
	if err != nil {
		t.Fatal(err)
	}
	market, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Name: "Market", CreatedAt: moment, Version: moment})
	if err != nil {
		t.Fatal(err)
	}
	addSoap := func(l *app.SavedGroceryList) error {
		l.Entries = append(l.Entries, app.GroceryEntry{Name: "Soap"})
		return nil
	}
	for range 2 {
		if _, err := s.UpdateGroceryListOnce(ctx, shop.ID, "4b1e", addSoap, nil); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.UpdateGroceryListOnce(ctx, market.ID, "4b1e", addSoap, nil)
	if err != nil || len(got.Entries) != 1 {
		t.Fatalf("the same key on another list: %+v %v", got, err)
	}
	if got, _ := s.GetGroceryList(ctx, shop.ID); len(got.Entries) != 1 || !slices.Equal(got.AppliedKeys, []string{"4b1e"}) {
		t.Fatalf("a key applied twice to one list: %+v", got)
	}
	// A key already applied runs the repeat in place of the change, and saves it.
	checkSoap := func(l *app.SavedGroceryList) error {
		l.Entries[0].Checked = true
		return nil
	}
	if _, err := s.UpdateGroceryListOnce(ctx, shop.ID, "4b1e", addSoap, checkSoap); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetGroceryList(ctx, shop.ID); len(got.Entries) != 1 || !got.Entries[0].Checked || !slices.Equal(got.AppliedKeys, []string{"4b1e"}) {
		t.Fatalf("a repeated key: %+v", got)
	}

	// A change that's refused leaves the key free to be applied again.
	rejected := errors.New("rejected")
	refuse := func(*app.SavedGroceryList) error { return rejected }
	if _, err := s.UpdateGroceryListOnce(ctx, shop.ID, "c0de", refuse, nil); !errors.Is(err, rejected) {
		t.Fatalf("refused change: %v", err)
	}
	if got, err := s.UpdateGroceryListOnce(ctx, shop.ID, "c0de", addSoap, nil); err != nil || len(got.Entries) != 2 || !slices.Equal(got.AppliedKeys, []string{"4b1e", "c0de"}) {
		t.Fatalf("a key after a refused change: %+v %v", got, err)
	}

	for _, l := range []app.SavedGroceryList{shop, market} {
		if err := s.DeleteGroceryList(ctx, l.ID); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM mealprep_grocery_applied_keys").Scan(&n); err != nil || n != 0 {
		t.Fatalf("applied keys outlive their lists: %d rows, %v", n, err)
	}
}

func TestAnEntryKeepsTheAddKeyThatBroughtItIn(t *testing.T) {
	s := store.NewGroceryLists(open(t))
	ctx := context.Background()
	l, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Name: "Shop", CreatedAt: moment, Version: moment, Entries: []app.GroceryEntry{{Name: "Bread"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateGroceryListOnce(ctx, l.ID, "a1", func(l *app.SavedGroceryList) error {
		l.Entries = append(l.Entries, app.GroceryEntry{Name: "Soap", AddKey: "a1"})
		return nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	// A later change of the entry keeps it.
	if _, err = s.UpdateGroceryList(ctx, l.ID, func(l *app.SavedGroceryList) error {
		l.Entries[1].Name = "Hand soap"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetGroceryList(ctx, l.ID)
	if err != nil || len(got.Entries) != 2 || got.Entries[0].AddKey != "" || got.Entries[1].AddKey != "a1" || got.Entries[1].Name != "Hand soap" {
		t.Fatalf("entries %+v %v", got.Entries, err)
	}
}

func TestAtomicListUpdatePreservesIDsAndRollsBackRejectedChanges(t *testing.T) {
	s := store.NewGroceryLists(open(t))
	ctx := context.Background()
	amount := 2.0
	l, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Name: "Shop", CreatedAt: moment, Version: moment, Entries: []app.GroceryEntry{{Name: "Milk", Amount: &amount, Shares: []app.GroceryShare{{RecipeName: "Soup", PlanName: "Week", Amount: 2}}}}})
	if err != nil {
		t.Fatal(err)
	}
	first := l.Entries[0].ID
	l, err = s.UpdateGroceryList(ctx, l.ID, func(l *app.SavedGroceryList) error {
		l.Entries[0].Checked = true
		l.Entries = append(l.Entries, app.GroceryEntry{Name: "Soap"})
		return nil
	})
	if err != nil || l.Entries[0].ID != first || l.Entries[1].ID <= first {
		t.Fatalf("update %+v %v", l, err)
	}
	rejected := errors.New("rejected")
	reverted, err := s.UpdateGroceryList(ctx, l.ID, func(l *app.SavedGroceryList) error {
		l.Name = "Lost"
		*l.Entries[0].Amount = 99
		l.Entries[0].Shares[0].Amount = 99
		return rejected
	})
	if *reverted.Entries[0].Amount != 2 || reverted.Entries[0].Shares[0].Amount != 2 {
		t.Fatalf("rejected callback changed returned snapshot: %+v", reverted)
	}
	got, _ := s.GetGroceryList(ctx, l.ID)
	if !errors.Is(err, rejected) || got.Name != "Shop" || !got.Entries[0].Checked {
		t.Fatalf("rollback %+v %v", got, err)
	}
}

func TestConcurrentListMutationsReadTheLatestVersion(t *testing.T) {
	db := open(t)
	s := store.NewGroceryLists(db)
	ctx := context.Background()
	l, err := s.CreateGroceryList(ctx, app.SavedGroceryList{Name: "Shop", CreatedAt: moment, Version: moment, Entries: []app.GroceryEntry{{Name: "Milk"}}})
	if err != nil {
		t.Fatal(err)
	}
	const changes = 12
	errors := make(chan error, changes)
	start := make(chan struct{})
	for range changes {
		go func() {
			<-start
			// Independent adapters share only the database, as separate requests do.
			_, err := store.NewGroceryLists(db).UpdateGroceryList(ctx, l.ID, func(current *app.SavedGroceryList) error {
				current.Entries[0].Position++
				current.Version = current.Version.Add(time.Nanosecond)
				return nil
			})
			errors <- err
		}()
	}
	close(start)
	for range changes {
		if err := <-errors; err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.GetGroceryList(ctx, l.ID)
	if err != nil || got.Entries[0].Position != 12 || !got.Version.Equal(moment.Add(12*time.Nanosecond)) {
		t.Fatalf("concurrent updates: %+v %v", got, err)
	}
}
