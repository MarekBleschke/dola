package app

import (
	"context"
	"errors"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var ErrInvalidGroceryMove = errors.New("a move after an item must name that item")

// GroceryMove is a relative move made on the device: the moved items, in the
// order they land, and where they go. Every other item keeps its place in the
// order, so items added elsewhere meanwhile stay where they were.
type GroceryMove struct {
	Key   string                  `json:"key" minLength:"1" maxLength:"64" doc:"Makes the move safe to repeat: a move with a key already applied to this grocery list changes nothing."`
	IDs   []int64                 `json:"ids,omitempty" nullable:"false" doc:"The moved items, in the order they land. Items no longer on the list are skipped."`
	Items []GroceryItemRef        `json:"items,omitempty" nullable:"false" doc:"The moved items by id or add key, in the order they land, instead of ids."`
	Place domain.GroceryMovePlace `json:"place" enum:"top,bottom,after" doc:"Where the items go: the top, the bottom, or right after the item named by after or afterAddKey."`
	After *int64                  `json:"after,omitempty" doc:"The item the moved items go after. When it is one of them, they go after the nearest other item above it. When it is no longer on the list, they go where the earliest of them is."`
	// AfterAddKey names the anchor by the key of the add that brought it in.
	AfterAddKey string `json:"afterAddKey,omitempty" maxLength:"64" doc:"The item the moved items go after, named by the key of the add that brought it in, instead of after."`
}

// Move applies a relative move once per key. Items that no longer exist are
// skipped; an anchor that no longer exists leaves the block where its earliest
// surviving item is, or at the top.
func (g *GroceryLists) Move(ctx context.Context, id int64, move GroceryMove) (GroceryList, error) {
	if move.Place == domain.GroceryMoveAfter && move.After == nil && move.AfterAddKey == "" {
		return GroceryList{}, ErrInvalidGroceryMove
	}
	l, err := g.store.UpdateGroceryListOnce(ctx, id, move.Key, func(l *SavedGroceryList) error {
		items := mergeGroceryList(*l).Items
		order := make([]int64, len(items))
		for i, item := range items {
			order[i] = item.ID
		}
		ids, after := resolvedMove(*l, move)
		domain.OrderSavedGroceryList(l, domain.MovedGroceryOrder(order, ids, move.Place, after))
		g.touch(l)
		return nil
	}, nil)
	return mergeGroceryList(l), err
}

// resolvedMove names the moved items and the anchor by id, for the items named
// by add key. An add key that names no item stands for an item no longer there.
func resolvedMove(l SavedGroceryList, move GroceryMove) (ids []int64, after int64) {
	ids = move.IDs
	if move.Items != nil {
		ids = make([]int64, 0, len(move.Items))
		for _, ref := range move.Items {
			ids = append(ids, idOf(l, ref))
		}
	}
	if move.After != nil {
		after = *move.After
	}
	if move.AfterAddKey != "" {
		after = idOf(l, GroceryItemRef{AddKey: move.AfterAddKey})
	}
	return ids, after
}
