package app

import (
	"context"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// MaxPastedGroceryItems is how many grocery items one add can bring in.
const MaxPastedGroceryItems = domain.MaxPastedLines

var ErrTooManyGroceryItems = fmt.Errorf("At most %d grocery items can be added at once.", MaxPastedGroceryItems)

// GroceryItemPreview is one pasted line read as a grocery item added by hand,
// before anything is saved.
type GroceryItemPreview struct {
	Name     string                `json:"name"`
	Amount   *float64              `json:"amount,omitempty"`
	Unit     string                `json:"unit,omitempty"`
	Warnings []GroceryParseWarning `json:"warnings" nullable:"false"`
}

// GroceryParseWarning uses the codes of the ingredient parser.
type GroceryParseWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// PreviewItems reads text the way AddItems would, without saving anything.
func (g *GroceryLists) PreviewItems(ctx context.Context, id int64, text string) ([]GroceryItemPreview, error) {
	if _, err := g.store.GetGroceryList(ctx, id); err != nil {
		return nil, err
	}
	return handAddedItems(text)
}

// handAddedEntries is the entries AddItems saves for text.
func handAddedEntries(text string) ([]GroceryEntry, error) {
	items, err := handAddedItems(text)
	if err != nil {
		return nil, err
	}
	entries := make([]GroceryEntry, 0, len(items))
	for _, item := range items {
		entries = append(entries, GroceryEntry{Name: item.Name, Amount: item.Amount, Unit: item.Unit, Shares: []GroceryShare{}})
	}
	return entries, nil
}

// handAddedItems reads text as grocery items added by hand, one per pasted
// line (domain.PastedLines). Quick add, Paste a list and its
// preview all go through it, so the preview always matches what gets added.
func handAddedItems(text string) ([]GroceryItemPreview, error) {
	items := []GroceryItemPreview{}
	for _, line := range domain.PastedLines(text) {
		parsed := domain.ParseExtra(line)
		if parsed.Name == "" || !domain.ValidGroceryAmount(parsed.Amount) {
			return nil, ErrInvalidGroceryItem
		}
		_, found := domain.ParseIngredient(line)
		warnings := make([]GroceryParseWarning, 0, len(found))
		for _, w := range found {
			warnings = append(warnings, GroceryParseWarning{Code: string(w.Code), Message: w.Message})
		}
		items = append(items, GroceryItemPreview{Name: parsed.Name, Amount: parsed.Amount, Unit: parsed.Unit, Warnings: warnings})
	}
	if len(items) > MaxPastedGroceryItems {
		return nil, ErrTooManyGroceryItems
	}
	if len(items) == 0 {
		return nil, ErrInvalidGroceryItem
	}
	return items, nil
}
