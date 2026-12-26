package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var ErrInvalidGroceryItem = domain.ErrInvalidGroceryItem
var ErrGroceryItemNotFound = domain.ErrGroceryItemNotFound
var ErrGroceryUndoExpired = errors.New("This removal can no longer be undone.")

type GroceryRemoval struct {
	List      GroceryList `json:"list"`
	UndoToken string      `json:"undoToken"`
}
type groceryUndo struct {
	listID int64
	// key is the key the removal was sent with, if any.
	key     string
	entries []GroceryEntry
	expires time.Time
}

// GroceryAdd is a waiting add, or text added to a grocery list by hand. With a
// key, the add is applied to that list at most once: repeating it adds nothing
// and only sets the grocery check of the items its text names, so a check made
// on the device after an earlier send still arrives. Checked sets the grocery
// check on the entries it creates, made at CheckedAt when the device gave one.
type GroceryAdd struct {
	Text      string     `json:"text"`
	Key       string     `json:"key,omitempty" maxLength:"64" doc:"Makes the add safe to repeat: an add with a key already applied to this grocery list adds nothing and only sets the check of the items its text names."`
	Checked   bool       `json:"checked,omitempty" doc:"Creates the entries already checked."`
	CheckedAt *time.Time `json:"checkedAt,omitempty" doc:"When the add was checked on the device, which places its items in the cart. Without it, the server's time is used."`
}

func (g *GroceryLists) AddItems(ctx context.Context, id int64, add GroceryAdd) (GroceryList, error) {
	entries, err := handAddedEntries(add.Text)
	if err != nil {
		return GroceryList{}, err
	}
	update := g.store.UpdateGroceryList
	if add.Key != "" {
		update = func(ctx context.Context, id int64, change func(*SavedGroceryList) error) (SavedGroceryList, error) {
			return g.store.UpdateGroceryListOnce(ctx, id, add.Key, change, func(l *SavedGroceryList) error {
				g.checkAddedItems(l, entries, add.Checked, add.CheckedAt)
				return nil
			})
		}
	}
	l, err := update(ctx, id, func(l *SavedGroceryList) error {
		top := 0
		for _, e := range l.Entries {
			if e.Position < top {
				top = e.Position
			}
		}
		var checkedAt *time.Time
		if add.Checked {
			at := g.checkTime(l, add.CheckedAt)
			checkedAt = &at
		}
		for i := range entries {
			entries[i].AddKey = add.Key
			entries[i].Position = top - len(entries) + i
			entries[i].Checked = add.Checked
			entries[i].CheckedAt = checkedAt
		}
		l.Entries = append(l.Entries, entries...)
		g.touch(l)
		return nil
	})
	return mergeGroceryList(l), err
}

// checkAddedItems sets the grocery check of the items an add's entries went
// into, as a check on those items would (see ADR 0004). An item edited or
// removed since is skipped. The version changes only when a check does.
func (g *GroceryLists) checkAddedItems(l *SavedGroceryList, added []GroceryEntry, checked bool, checkedAt *time.Time) {
	changed := false
	for _, item := range mergeGroceryList(*l).Items {
		if !slices.ContainsFunc(added, func(e GroceryEntry) bool { return domain.MatchesGroceryItem(e, item) }) {
			continue
		}
		if g.checkItem(l, item, checked, checkedAt) {
			changed = true
		}
	}
	if changed {
		g.touch(l)
	}
}

// RemoveItem removes a grocery item and keeps its entries for an undo. With a
// key (a waiting removal from the device), the removal is applied to that list
// at most once, and removing an item that is already gone succeeds without
// effect. Sending it again answers the undo token of its first send, if any.
func (g *GroceryLists) RemoveItem(ctx context.Context, id int64, ref GroceryItemRef, key string) (GroceryRemoval, error) {
	var random [24]byte
	if _, err := rand.Read(random[:]); err != nil {
		return GroceryRemoval{}, err
	}
	token := hex.EncodeToString(random[:])
	removed := []GroceryEntry{}
	change := func(l *SavedGroceryList) error {
		item, err := itemOf(*l, ref)
		if key != "" && errors.Is(err, ErrGroceryItemNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		kept := []GroceryEntry{}
		for _, e := range l.Entries {
			if domain.MatchesGroceryItem(e, item) {
				removed = append(removed, e)
			} else {
				kept = append(kept, e)
			}
		}
		l.Entries = kept
		g.touch(l)
		return nil
	}
	l, err := g.updateOnce(ctx, id, key, change)
	if err != nil {
		return GroceryRemoval{}, err
	}
	g.undoMu.Lock()
	defer g.undoMu.Unlock()
	for t, u := range g.undos {
		if !g.now().Before(u.expires) {
			delete(g.undos, t)
		}
	}
	if len(removed) == 0 {
		return GroceryRemoval{mergeGroceryList(l), g.undoOf(id, key)}, nil
	}
	g.undos[token] = groceryUndo{id, key, removed, g.now().Add(10 * time.Minute)}
	return GroceryRemoval{mergeGroceryList(l), token}, nil
}

// updateOnce changes a list, at most once for a key when one is given.
func (g *GroceryLists) updateOnce(ctx context.Context, id int64, key string, change func(*SavedGroceryList) error) (SavedGroceryList, error) {
	if key == "" {
		return g.store.UpdateGroceryList(ctx, id, change)
	}
	return g.store.UpdateGroceryListOnce(ctx, id, key, change, nil)
}

// undoOf is the undo token of a list's removal sent with this key, or "".
// Callers hold undoMu.
func (g *GroceryLists) undoOf(listID int64, key string) string {
	for t, u := range g.undos {
		if key != "" && u.listID == listID && u.key == key {
			return t
		}
	}
	return ""
}

// GroceryUndo undoes a removal named by the undo token it answered or, for a
// waiting removal sent from the device, by the removal's key, so the device can
// undo it without having seen the reply. With a key of its own, the undo is
// applied to that list at most once.
type GroceryUndo struct {
	Token   string `json:"token,omitempty" doc:"The undo token the removal answered."`
	Removal string `json:"removal,omitempty" maxLength:"64" doc:"The key the removal was sent with, in place of its undo token."`
	Key     string `json:"key,omitempty" maxLength:"64" doc:"Makes the undo safe to repeat: an undo with a key already applied to this grocery list changes nothing."`
}

func (g *GroceryLists) UndoRemoval(ctx context.Context, id int64, request GroceryUndo) (GroceryList, error) {
	g.undoMu.Lock()
	defer g.undoMu.Unlock()
	token := request.Token
	if token == "" {
		token = g.undoOf(id, request.Removal)
	}
	l, err := g.updateOnce(ctx, id, request.Key, func(l *SavedGroceryList) error {
		undo, ok := g.undos[token]
		if !ok || undo.listID != id || !g.now().Before(undo.expires) {
			return ErrGroceryUndoExpired
		}
		for _, e := range undo.entries {
			if slices.ContainsFunc(l.Entries, func(existing GroceryEntry) bool { return existing.ID == e.ID }) {
				return ErrGroceryUndoExpired
			}
		}
		l.Entries = append(l.Entries, undo.entries...)
		slices.SortFunc(l.Entries, func(a, b GroceryEntry) int {
			if a.ID < b.ID {
				return -1
			}
			if a.ID > b.ID {
				return 1
			}
			return 0
		})
		g.touch(l)
		return nil
	})
	if err == nil || errors.Is(err, ErrGroceryListNotFound) {
		delete(g.undos, token)
	}
	return mergeGroceryList(l), err
}
