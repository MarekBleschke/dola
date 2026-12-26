package domain

import "slices"

// GroceryMovePlace is where a relative move puts its items in the Custom
// order: the top, the bottom, or right after a given item.
type GroceryMovePlace string

const (
	GroceryMoveTop    GroceryMovePlace = "top"
	GroceryMoveBottom GroceryMovePlace = "bottom"
	GroceryMoveAfter  GroceryMovePlace = "after"
)

// MovedGroceryOrder is the order of item ids with a relative move applied
// (ADR 0006): the moved items land in the order given, ids no longer in the
// order are skipped, and every other item keeps its place. Placed after one of
// the moved items, the block goes after the nearest other item above it;
// placed after an item no longer there, the block goes where its earliest item
// is. The device applies a waiting move the same way (applyMove in
// web/src/groceries/customOrder.ts); testdata/grocery_moves.json holds the cases
// both are tested against.
func MovedGroceryOrder(order, moved []int64, place GroceryMovePlace, after int64) []int64 {
	present := map[int64]bool{}
	for _, id := range order {
		present[id] = true
	}
	picked := map[int64]bool{}
	var block []int64
	for _, id := range moved {
		if present[id] && !picked[id] {
			picked[id] = true
			block = append(block, id)
		}
	}
	var rest []int64
	for _, id := range order {
		if !picked[id] {
			rest = append(rest, id)
		}
	}
	at := 0
	switch place {
	case GroceryMoveBottom:
		at = len(rest)
	case GroceryMoveAfter:
		// The block goes after the nearest other item at or above the anchor;
		// without the anchor, above the block's earliest item.
		end := -1
		for i, id := range order {
			if id == after || (!present[after] && picked[id]) {
				end = i
				break
			}
		}
		for i := end; i >= 0; i-- {
			if !picked[order[i]] {
				at = slices.Index(rest, order[i]) + 1
				break
			}
		}
	}
	return slices.Concat(rest[:at], block, rest[at:])
}

// OrderSavedGroceryList puts the list's items in the given order of merged
// item ids: every entry behind an item takes the item's place. An item not in
// the order goes first.
func OrderSavedGroceryList(l *SavedGroceryList, order []int64) {
	positions := make(map[int64]int, len(order))
	for pos, id := range order {
		positions[id] = pos
	}
	items := MergeGroceryList(*l).Items
	for i := range l.Entries {
		e := &l.Entries[i]
		for _, item := range items {
			if MatchesGroceryItem(*e, item) {
				e.Position = positions[item.ID]
				break
			}
		}
	}
}
