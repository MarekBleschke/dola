package app

import (
	"context"
	"errors"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// GroceryItemChange is a waiting edit from the device: it carries only the
// fields that were changed, and the server applies them on top of the item as
// it is when the change arrives (see ADR 0006). Its key makes it safe to send
// again: a change whose key the list already holds changes nothing.
type GroceryItemChange struct {
	Key         string   `json:"key" minLength:"1" maxLength:"64" doc:"Made on the device; a change with a key already applied to this grocery list changes nothing."`
	ItemID      int64    `json:"itemId,omitempty" doc:"The item to change."`
	AddKey      string   `json:"addKey,omitempty" maxLength:"64" doc:"Names the item by the key of the add that brought it in, instead of itemId."`
	Text        *string  `json:"text,omitempty" maxLength:"200" doc:"The item's new text, read as quick add reads it; it replaces the name, amount and unit, and the other fields are ignored."`
	Name        *string  `json:"name,omitempty" doc:"The item's new name; left out, the name stays."`
	Amount      *float64 `json:"amount,omitempty" doc:"The item's new amount; left out, the amount stays."`
	ClearAmount bool     `json:"clearAmount,omitempty" doc:"Removes the item's amount. Recipe items need one."`
	Unit        *string  `json:"unit,omitempty" doc:"The item's new unit, empty for none; left out, the unit stays."`
}

// ChangeItem applies a keyed partial edit of a grocery item at most once. A
// change of an item that no longer exists is skipped, as a check is. The item
// can be named by its add key, and a text edit, of an item that was edited as
// typed on the device, is read as quick add reads it.
func (g *GroceryLists) ChangeItem(ctx context.Context, id int64, change GroceryItemChange) (GroceryList, error) {
	l, err := g.store.UpdateGroceryListOnce(ctx, id, change.Key, func(l *SavedGroceryList) error {
		item, err := itemOf(*l, GroceryItemRef{ID: change.ItemID, AddKey: change.AddKey})
		if errors.Is(err, ErrGroceryItemNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		fields := domain.GroceryItemFields{Text: change.Text, Name: change.Name, Amount: change.Amount, ClearAmount: change.ClearAmount, Unit: change.Unit}
		if err := domain.EditSavedGroceryItem(l, item.ID, domain.ChangedGroceryItem(item, fields)); err != nil {
			return err
		}
		g.touch(l)
		return nil
	}, nil)
	return mergeGroceryList(l), err
}
