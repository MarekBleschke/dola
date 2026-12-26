package app

import (
	"context"
	"errors"
	"strings"
)

// RenameOnce renames a grocery list under a key made on the device (ADR 0006).
// The rename carries only the name, and a key already applied to the list
// leaves it as it is, so sending it again after a lost reply never undoes a
// later rename.
func (g *GroceryLists) RenameOnce(ctx context.Context, id int64, name, key string) (GroceryList, error) {
	if key == "" {
		return g.Rename(ctx, id, name)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return GroceryList{}, ErrInvalidGroceryListName
	}
	l, err := g.store.UpdateGroceryListOnce(ctx, id, key, func(l *SavedGroceryList) error {
		l.Name = name
		g.touch(l)
		return nil
	}, nil)
	return mergeGroceryList(l), err
}

// DeleteOnce deletes a grocery list under a key made on the device (ADR 0006).
// The device's call is final: the list goes whatever was added to it elsewhere,
// and a list that is already gone, deleted before or by this same delete sent
// earlier, counts as deleted. List ids are never reused, so sending it again
// can never reach another list.
func (g *GroceryLists) DeleteOnce(ctx context.Context, id int64, key string) error {
	err := g.Delete(ctx, id)
	if key != "" && errors.Is(err, ErrGroceryListNotFound) {
		return nil
	}
	return err
}
