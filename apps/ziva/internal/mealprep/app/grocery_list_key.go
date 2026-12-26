package app

import (
	"context"
	"errors"
	"strconv"
)

// ErrInvalidGroceryListKey is a list key that could be taken for a list id.
var ErrInvalidGroceryListKey = errors.New("a list key can't be a number")

// A list key is made on the device when it creates a grocery list offline
// (ADR 0006). The server creates the list under it once, and the key names the
// list wherever its id does, so the changes the device made behind the creation
// need no mapping to the id the server gave it.

// ListID is the id of the grocery list a reference names: the list's id, or
// its list key.
func (g *GroceryLists) ListID(ctx context.Context, ref string) (int64, error) {
	if id, ok := listIDIn(ref); ok {
		return id, nil
	}
	return g.store.GroceryListIDByKey(ctx, ref)
}

// CreateOnce creates a grocery list under a list key. Creating again with the
// same key, after a lost reply, returns the list created the first time.
func (g *GroceryLists) CreateOnce(ctx context.Context, name string, planID *int64, key string) (GroceryList, error) {
	if key == "" {
		return g.Create(ctx, name, planID)
	}
	if _, ok := listIDIn(key); ok {
		return GroceryList{}, ErrInvalidGroceryListKey
	}
	if id, err := g.store.GroceryListIDByKey(ctx, key); err == nil {
		return g.Get(ctx, id)
	}
	return g.create(ctx, name, planID, key)
}

// listIDIn reads a reference made of digits as a list's id; any other
// reference is a list key, which can't be a number.
func listIDIn(ref string) (int64, bool) {
	id, err := strconv.ParseInt(ref, 10, 64)
	return id, err == nil
}
