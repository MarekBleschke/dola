package app

import "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"

// GroceryItemRef names a grocery item by its id, or by the key of the add made
// on a device that brought it in. A device names an item it added by that key
// until it learns the item's id; the key names the item once the add is applied.
type GroceryItemRef struct {
	ID     int64  `json:"id,omitempty" doc:"The item's id."`
	AddKey string `json:"addKey,omitempty" maxLength:"64" doc:"The key of the add that brought the item in, instead of its id."`
}

// itemOf finds the item a reference names: by add key when it has one, else by id.
func itemOf(l SavedGroceryList, ref GroceryItemRef) (GroceryItem, error) {
	if ref.AddKey != "" {
		return domain.FindGroceryItemByAddKey(l, ref.AddKey)
	}
	return domain.FindGroceryItem(l, ref.ID)
}

// idOf is the id of the item a reference names, or 0 when it names none.
func idOf(l SavedGroceryList, ref GroceryItemRef) int64 {
	item, err := itemOf(l, ref)
	if err != nil {
		return 0
	}
	return item.ID
}
