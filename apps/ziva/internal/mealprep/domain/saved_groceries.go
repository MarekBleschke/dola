package domain

import (
	"errors"
	"math"
	"slices"
	"strings"
	"time"
)

// SavedGroceryList stores copied values, independent of recipes and plans.
type SavedGroceryList struct {
	ID int64
	// Key is the list key a device made when it created the list offline, if it
	// did (ADR 0006). It names the list wherever its id does.
	Key       string
	Name      string
	CreatedAt time.Time
	Version   time.Time
	Entries   []GroceryEntry
	// AppliedKeys are the keys of the keyed changes already applied to the list
	// (adds, moves, edits and the rest), each applied once.
	AppliedKeys []string
}
type GroceryEntry struct {
	ID       int64
	Name     string
	Amount   *float64
	Unit     string
	Position int
	Checked  bool
	// CheckedAt is when the entry was last checked. It is nil while the entry is
	// not checked, and for checks made before check times were kept.
	CheckedAt *time.Time
	Shares    []GroceryShare
	// AddKey is the key of the add made on a device that brought the entry in
	// (a quick add, or one item of a plan add), so later changes from that
	// device can name the item by it before they know its id.
	AddKey string
}
type GroceryShare struct {
	RecipeName string  `json:"recipeName"`
	PlanName   string  `json:"planName"`
	Amount     float64 `json:"amount"`
}

// SavedGroceryItem merges copied entries for shopping and editing. The plan
// generator continues to use GroceryItem and GroceryList.
type SavedGroceryItem struct {
	ID       int64    `json:"id"`
	Name     string   `json:"name"`
	Amount   *float64 `json:"amount,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Position int      `json:"position"`
	Checked  bool     `json:"checked"`
	// CheckedAt is the latest check time of the item's entries, set only while
	// the item is checked.
	CheckedAt *time.Time     `json:"checkedAt,omitempty" doc:"When the item was last checked, to the millisecond. Absent while the item is not checked, and for items checked before check times were kept."`
	Shares    []GroceryShare `json:"shares" nullable:"false"`
	AddKeys   []string       `json:"addKeys,omitempty" nullable:"false" doc:"The keys of the adds made on a device that brought this item's entries in. Changes can name the item by any of them instead of its id."`
}
type SavedGroceryListView struct {
	ID          int64              `json:"id"`
	Key         string             `json:"key,omitempty" doc:"The list key the device made when it created this grocery list offline."`
	Name        string             `json:"name"`
	CreatedAt   time.Time          `json:"createdAt"`
	Version     time.Time          `json:"version"`
	Items       []SavedGroceryItem `json:"items" nullable:"false"`
	AppliedKeys []string           `json:"appliedKeys" nullable:"false" doc:"The keys of the adds already applied to this grocery list, so a device can tell which of its waiting adds the list holds."`
}
type SavedGroceryListSummary struct {
	ID         int64     `json:"id"`
	Key        string    `json:"key,omitempty" doc:"The list key the device made when it created this grocery list offline."`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"createdAt"`
	Version    time.Time `json:"version"`
	ItemsToBuy int       `json:"itemsToBuy"`
	ItemCount  int       `json:"itemCount"`
}

// MergeGroceryList projects stored entries into the shared read/edit model.
// Identity is determined by entry age (id), independently of custom order.
func MergeGroceryList(l SavedGroceryList) SavedGroceryListView {
	out := SavedGroceryListView{ID: l.ID, Key: l.Key, Name: l.Name, CreatedAt: l.CreatedAt, Version: l.Version, Items: []SavedGroceryItem{}, AppliedKeys: append([]string{}, l.AppliedKeys...)}
	entries := slices.Clone(l.Entries)
	slices.SortFunc(entries, func(a, b GroceryEntry) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	for _, e := range entries {
		index := slices.IndexFunc(out.Items, func(i SavedGroceryItem) bool { return MatchesGroceryItem(e, i) })
		if index < 0 {
			out.Items = append(out.Items, SavedGroceryItem{ID: e.ID, Name: e.Name, Unit: e.Unit, Position: e.Position, Checked: true, Shares: []GroceryShare{}})
			index = len(out.Items) - 1
		}
		item := &out.Items[index]
		if e.Amount != nil {
			if item.Amount == nil {
				n := 0.0
				item.Amount = &n
			}
			*item.Amount += *e.Amount
		}
		item.Checked = item.Checked && e.Checked
		if e.CheckedAt != nil && (item.CheckedAt == nil || e.CheckedAt.After(*item.CheckedAt)) {
			at := *e.CheckedAt
			item.CheckedAt = &at
		}
		item.Shares = append(item.Shares, e.Shares...)
		if e.AddKey != "" && !slices.Contains(item.AddKeys, e.AddKey) {
			item.AddKeys = append(item.AddKeys, e.AddKey)
		}
	}
	for i := range out.Items {
		if !out.Items[i].Checked {
			out.Items[i].CheckedAt = nil
		}
	}
	slices.SortStableFunc(out.Items, func(a, b SavedGroceryItem) int {
		if a.Position != b.Position {
			return a.Position - b.Position
		}
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return out
}

var ErrInvalidGroceryItem = errors.New("Use a name and an amount greater than zero; recipe items need an amount.")
var ErrGroceryItemNotFound = errors.New("This grocery item no longer exists.")

type GroceryItemEdit struct {
	Name   string   `json:"name"`
	Amount *float64 `json:"amount,omitempty"`
	Unit   string   `json:"unit,omitempty"`
}

func FindGroceryItem(l SavedGroceryList, id int64) (SavedGroceryItem, error) {
	for _, item := range MergeGroceryList(l).Items {
		if item.ID == id {
			return item, nil
		}
	}
	return SavedGroceryItem{}, ErrGroceryItemNotFound
}

// FindGroceryItemByAddKey finds the item that holds the entries an add with
// this key brought in. An item merged into another since is found as that one.
func FindGroceryItemByAddKey(l SavedGroceryList, key string) (SavedGroceryItem, error) {
	for _, item := range MergeGroceryList(l).Items {
		if key != "" && slices.Contains(item.AddKeys, key) {
			return item, nil
		}
	}
	return SavedGroceryItem{}, ErrGroceryItemNotFound
}
func MatchesGroceryItem(e GroceryEntry, i SavedGroceryItem) bool {
	return strings.EqualFold(e.Name, i.Name) && e.Unit == i.Unit
}
func ValidGroceryAmount(a *float64) bool {
	return a == nil || (*a > 0 && !math.IsInf(*a, 0) && !math.IsNaN(*a))
}

func EditSavedGroceryItem(l *SavedGroceryList, itemID int64, edit GroceryItemEdit) error {
	edit.Name = strings.TrimSpace(edit.Name)
	edit.Unit = strings.TrimSpace(edit.Unit)
	if edit.Name == "" || !ValidGroceryAmount(edit.Amount) {
		return ErrInvalidGroceryItem
	}
	item, err := FindGroceryItem(*l, itemID)
	if err != nil {
		return err
	}
	if len(item.Shares) > 0 && edit.Amount == nil {
		return ErrInvalidGroceryItem
	}
	// Calculate on copies so rejected arithmetic never leaks a partial edit.
	entries := slices.Clone(l.Entries)
	for i, e := range entries {
		if MatchesGroceryItem(e, item) {
			e.Name = edit.Name
			e.Unit = edit.Unit
			e.Shares = slices.Clone(e.Shares)
			switch {
			case edit.Amount == nil:
				e.Amount = nil
			case item.Amount == nil:
				if e.ID == item.ID {
					n := *edit.Amount
					e.Amount = &n
				}
			case *edit.Amount == *item.Amount:
				// Renaming or changing the unit must not introduce arithmetic drift.
			case e.Amount != nil:
				n := *e.Amount / *item.Amount * *edit.Amount
				if !ValidGroceryAmount(&n) {
					return ErrInvalidGroceryItem
				}
				e.Amount = &n
				for j := range e.Shares {
					e.Shares[j].Amount = e.Shares[j].Amount / *item.Amount * *edit.Amount
					if !ValidGroceryAmount(&e.Shares[j].Amount) {
						return ErrInvalidGroceryItem
					}
				}
			}
			entries[i] = e
		}
	}
	l.Entries = entries

	return nil
}
