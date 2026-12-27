package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var ErrGroceryListNotFound = errors.New("grocery list not found")
var ErrInvalidGroceryListName = errors.New("a grocery list needs a name")

// Aliases preserve the saved-list API and storage contracts.
type SavedGroceryList = domain.SavedGroceryList
type GroceryEntry = domain.GroceryEntry
type GroceryShare = domain.GroceryShare
type GroceryItem = domain.SavedGroceryItem
type GroceryList = domain.SavedGroceryListView
type GroceryListSummary = domain.SavedGroceryListSummary

type GroceryListStore interface {
	// CreateGroceryList creates a list. A list with a key another list already
	// has is not created: that list is returned instead.
	CreateGroceryList(context.Context, SavedGroceryList) (SavedGroceryList, error)
	// GroceryListIDByKey is the id of the list created under a list key, or
	// ErrGroceryListNotFound.
	GroceryListIDByKey(ctx context.Context, key string) (int64, error)
	GetGroceryList(context.Context, int64) (SavedGroceryList, error)
	ListGroceryLists(context.Context) ([]SavedGroceryList, error)
	UpdateGroceryList(context.Context, int64, func(*SavedGroceryList) error) (SavedGroceryList, error)
	// UpdateGroceryListOnce is UpdateGroceryList that also records key as applied
	// to the list, in the same transaction. When the key is already recorded for
	// that list, repeat runs in place of change; a nil repeat leaves the list as
	// it is.
	UpdateGroceryListOnce(ctx context.Context, id int64, key string, change, repeat func(*SavedGroceryList) error) (SavedGroceryList, error)
	DeleteGroceryList(context.Context, int64) error
}
type GroceryLists struct {
	store   GroceryListStore
	plans   *Plans
	recipes *Recipes
	now     func() time.Time
	undoMu  sync.Mutex
	undos   map[string]groceryUndo
}

func NewGroceryLists(store GroceryListStore, plans *Plans, recipes *Recipes, now func() time.Time) *GroceryLists {
	return &GroceryLists{store: store, plans: plans, recipes: recipes, now: now, undos: map[string]groceryUndo{}}
}
func (g *GroceryLists) Create(ctx context.Context, name string, planID *int64) (GroceryList, error) {
	return g.create(ctx, name, planID, "")
}
func (g *GroceryLists) create(ctx context.Context, name string, planID *int64, key string) (GroceryList, error) {
	name = strings.TrimSpace(name)
	entries := []GroceryEntry{}
	if planID != nil {
		view, err := g.plans.View(ctx, *planID)
		if err != nil {
			return GroceryList{}, err
		}
		if name == "" {
			name = view.Plan.Name
		}
		entries = groceryPlanEntries(view)
	}
	if name == "" {
		name = "Groceries"
	}
	at := g.now()
	l, err := g.store.CreateGroceryList(ctx, SavedGroceryList{Key: key, Name: name, CreatedAt: at, Version: at, Entries: entries})
	if err != nil {
		return GroceryList{}, err
	}
	return mergeGroceryList(l), nil
}
func (g *GroceryLists) Get(ctx context.Context, id int64) (GroceryList, error) {
	l, err := g.store.GetGroceryList(ctx, id)
	if err != nil {
		return GroceryList{}, err
	}
	return mergeGroceryList(l), nil
}
func (g *GroceryLists) Rename(ctx context.Context, id int64, name string) (GroceryList, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return GroceryList{}, ErrInvalidGroceryListName
	}
	l, err := g.store.UpdateGroceryList(ctx, id, func(l *SavedGroceryList) error {
		l.Name = name
		g.touch(l)
		return nil
	})
	return mergeGroceryList(l), err
}
func (g *GroceryLists) Delete(ctx context.Context, id int64) error {
	err := g.store.DeleteGroceryList(ctx, id)
	if err == nil {
		g.undoMu.Lock()
		defer g.undoMu.Unlock()
		for token, undo := range g.undos {
			if undo.listID == id {
				delete(g.undos, token)
			}
		}
	}
	return err
}
func (g *GroceryLists) List(ctx context.Context) ([]GroceryListSummary, error) {
	ls, err := g.store.ListGroceryLists(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(ls, func(a, b SavedGroceryList) int {
		if n := b.CreatedAt.Compare(a.CreatedAt); n != 0 {
			return n
		}
		return int(b.ID - a.ID)
	})
	out := make([]GroceryListSummary, 0, len(ls))
	for _, l := range ls {
		view := mergeGroceryList(l)
		left := 0
		for _, i := range view.Items {
			if !i.Checked {
				left++
			}
		}
		out = append(out, GroceryListSummary{ID: l.ID, Key: l.Key, Name: l.Name, CreatedAt: l.CreatedAt, Version: l.Version, ItemsToBuy: left, ItemCount: len(view.Items)})
	}
	return out, nil
}

func mergeGroceryList(l SavedGroceryList) GroceryList { return domain.MergeGroceryList(l) }

// GroceryCheck identifies a merged item by its oldest entry ID. CheckedAt is
// when a device checked the item; without it the server takes the time.
type GroceryCheck struct {
	ID        int64      `json:"id"`
	Checked   bool       `json:"checked"`
	CheckedAt *time.Time `json:"checkedAt,omitempty" doc:"When the item was checked on the device, which places it in the cart. Without it, the server's time is used, unless the item is already checked."`
}

func (g *GroceryLists) touch(l *SavedGroceryList) {
	at := g.now()
	if !at.After(l.Version) {
		at = l.Version.Add(time.Nanosecond)
	}
	l.Version = at
}

// checkTime is when a check is made: the device's time when it gave one,
// otherwise the server's, after every check time already on the list so that
// the item goes to the top of the cart. Times are kept to the millisecond, the
// precision browsers compare them at.
func (g *GroceryLists) checkTime(l *SavedGroceryList, given *time.Time) time.Time {
	if given != nil {
		return given.UTC().Truncate(time.Millisecond)
	}
	at := g.now().UTC().Truncate(time.Millisecond)
	for _, e := range l.Entries {
		if e.Checked && e.CheckedAt != nil && !at.After(*e.CheckedAt) {
			at = e.CheckedAt.Add(time.Millisecond)
		}
	}
	return at
}

// checkItem sets the grocery check on every entry of item, and says whether any
// entry changed. A check without a device time leaves an item that is already
// checked where it is in the cart.
func (g *GroceryLists) checkItem(l *SavedGroceryList, item GroceryItem, checked bool, given *time.Time) bool {
	var at *time.Time
	if checked {
		if given == nil && item.Checked {
			return false
		}
		t := g.checkTime(l, given)
		at = &t
	}
	changed := false
	for i := range l.Entries {
		e := &l.Entries[i]
		if domain.MatchesGroceryItem(*e, item) && (e.Checked != checked || !sameTime(e.CheckedAt, at)) {
			e.Checked = checked
			e.CheckedAt = at
			changed = true
		}
	}
	return changed
}

func sameTime(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}

// SetChecks applies the checks whatever happened to the list since the caller
// read it: the caller's check wins, and ids that no longer exist are skipped.
// See ADR 0004.
func (g *GroceryLists) SetChecks(ctx context.Context, id int64, checks []GroceryCheck) (GroceryList, error) {
	l, err := g.store.UpdateGroceryList(ctx, id, func(l *SavedGroceryList) error {
		items := mergeGroceryList(*l).Items
		for _, check := range checks {
			index := slices.IndexFunc(items, func(i GroceryItem) bool { return i.ID == check.ID })
			if index < 0 {
				continue
			}
			g.checkItem(l, items[index], check.Checked, check.CheckedAt)
		}
		g.touch(l)
		return nil
	})
	return mergeGroceryList(l), err
}
