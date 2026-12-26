package domain

// GroceryItemFields is a partial change of a grocery item: only the fields
// set change, on top of the item as it is when the change arrives (ADR 0006).
// A text replaces the name, amount and unit, read as quick add reads it, and
// the other fields are then ignored.
type GroceryItemFields struct {
	Text        *string
	Name        *string
	Amount      *float64
	ClearAmount bool
	Unit        *string
}

// ChangedGroceryItem is the edit that applies a partial change on top of the
// item as it is.
func ChangedGroceryItem(item SavedGroceryItem, change GroceryItemFields) GroceryItemEdit {
	if change.Text != nil {
		extra := ParseExtra(*change.Text)
		return GroceryItemEdit{Name: extra.Name, Amount: extra.Amount, Unit: extra.Unit}
	}
	edit := GroceryItemEdit{Name: item.Name, Amount: item.Amount, Unit: item.Unit}
	if change.Name != nil {
		edit.Name = *change.Name
	}
	if change.Unit != nil {
		edit.Unit = *change.Unit
	}
	switch {
	case change.ClearAmount:
		edit.Amount = nil
	case change.Amount != nil:
		edit.Amount = change.Amount
	}
	return edit
}
