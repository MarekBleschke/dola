package app

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// groceryPlanEntries copies the existing computed plan view, including provenance.
func groceryPlanEntries(view PlanView) []GroceryEntry {
	return copiedEntries(view.Groceries.Items, view.Plan.Name)
}

// copiedEntries copies computed items as the entries of a list. planName is
// empty for a recipe added on its own.
func copiedEntries(items []domain.GroceryItem, planName string) []GroceryEntry {
	entries := make([]GroceryEntry, 0, len(items))
	for i, item := range items {
		amount := item.Amount
		shares := make([]GroceryShare, 0, len(item.Recipes))
		for _, share := range item.Recipes {
			shares = append(shares, GroceryShare{RecipeName: share.RecipeName, PlanName: planName, Amount: share.Amount})
		}
		entries = append(entries, GroceryEntry{Name: item.Name, Amount: &amount, Unit: item.Unit, Position: i, Shares: shares})
	}
	return entries
}

// appendAtBottom adds a plan's entries after every item already on the list,
// keeping their order.
func appendAtBottom(l *SavedGroceryList, entries []GroceryEntry) {
	position := 0
	for _, entry := range l.Entries {
		if entry.Position >= position {
			position = entry.Position + 1
		}
	}
	for i := range entries {
		entries[i].Position += position
	}
	l.Entries = append(l.Entries, entries...)
}

// MaxPlanItems bounds the items one plan add made on a device can bring in.
const MaxPlanItems = 500

// GroceryPlanItem is one grocery item a device showed for a plan it added,
// with its recipe shares (copied recipe and plan names).
type GroceryPlanItem struct {
	Name      string         `json:"name" maxLength:"200"`
	Amount    float64        `json:"amount"`
	Unit      string         `json:"unit,omitempty" maxLength:"40"`
	Shares    []GroceryShare `json:"shares" nullable:"false" maxItems:"100"`
	Checked   bool           `json:"checked,omitempty" doc:"Creates the item's entry already checked, for an item checked on the device while the add waited."`
	CheckedAt *time.Time     `json:"checkedAt,omitempty" doc:"When the item was checked on the device, which places it in the cart. Without it, the server's time is used."`
	Key       string         `json:"key,omitempty" maxLength:"64" doc:"Made on the device; later changes can name the item by it, as by a quick add's key."`
}

// GroceryPlanItems is a plan added on a device: the items it showed, worked out
// from its saved copy of the plan's view. The server stores them as a plan add
// does and does not work the plan out again (ADR 0003, ADR 0006).
type GroceryPlanItems struct {
	Key   string            `json:"key" minLength:"1" maxLength:"64" doc:"Makes the add safe to repeat: items with a key already applied to this grocery list are not added again; only the checks of the items it names are set."`
	Items []GroceryPlanItem `json:"items" nullable:"false" maxItems:"500"`
}

// AddPlanItems appends the items at the bottom, as AddPlan does, at most once
// per key. Merging with items already there happens on read, so an item that
// gains an amount goes back to the items to buy. Repeating a key only sets the
// check of each item it named, so a check made on the device after an earlier
// send still arrives.
func (g *GroceryLists) AddPlanItems(ctx context.Context, id int64, add GroceryPlanItems) (GroceryList, error) {
	entries, err := planItemEntries(add.Items)
	if err != nil {
		return GroceryList{}, err
	}
	l, err := g.store.UpdateGroceryListOnce(ctx, id, add.Key, func(l *SavedGroceryList) error {
		for i, item := range add.Items {
			if item.Checked {
				at := g.checkTime(l, item.CheckedAt)
				entries[i].Checked = true
				entries[i].CheckedAt = &at
			}
		}
		appendAtBottom(l, entries)
		g.touch(l)
		return nil
	}, func(l *SavedGroceryList) error {
		changed := false
		for _, item := range mergeGroceryList(*l).Items {
			index := slices.IndexFunc(entries, func(e GroceryEntry) bool { return domain.MatchesGroceryItem(e, item) })
			// An item already to buy stays as it is, entries checked before the add included.
			if index >= 0 && (add.Items[index].Checked || item.Checked) && g.checkItem(l, item, add.Items[index].Checked, add.Items[index].CheckedAt) {
				changed = true
			}
		}
		if changed {
			g.touch(l)
		}
		return nil
	})
	return mergeGroceryList(l), err
}

func planItemEntries(items []GroceryPlanItem) ([]GroceryEntry, error) {
	if len(items) == 0 || len(items) > MaxPlanItems {
		return nil, ErrInvalidGroceryItem
	}
	entries := make([]GroceryEntry, 0, len(items))
	for i, item := range items {
		name := strings.TrimSpace(item.Name)
		amount := item.Amount
		if name == "" || amount <= 0 || !domain.ValidGroceryAmount(&amount) {
			return nil, ErrInvalidGroceryItem
		}
		shares := make([]GroceryShare, 0, len(item.Shares))
		for _, share := range item.Shares {
			if share.Amount < 0 || math.IsInf(share.Amount, 0) || math.IsNaN(share.Amount) {
				return nil, ErrInvalidGroceryItem
			}
			shares = append(shares, share)
		}
		entries = append(entries, GroceryEntry{Name: name, Amount: &amount, Unit: strings.TrimSpace(item.Unit), Position: i, Shares: shares, AddKey: item.Key})
	}
	return entries, nil
}
