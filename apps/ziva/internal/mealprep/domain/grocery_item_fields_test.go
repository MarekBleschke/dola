package domain_test

import (
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestChangedGroceryItemChangesOnlyTheFieldsSet(t *testing.T) {
	item := domain.SavedGroceryItem{Name: "milk", Amount: ptr(2), Unit: "l"}
	text := "500g oats"
	name := "oat milk"
	none := ""
	for _, tt := range []struct {
		name   string
		change domain.GroceryItemFields
		want   domain.GroceryItemEdit
	}{
		{"nothing", domain.GroceryItemFields{}, domain.GroceryItemEdit{Name: "milk", Amount: ptr(2), Unit: "l"}},
		{"a name", domain.GroceryItemFields{Name: &name}, domain.GroceryItemEdit{Name: "oat milk", Amount: ptr(2), Unit: "l"}},
		{"an amount", domain.GroceryItemFields{Amount: ptr(3)}, domain.GroceryItemEdit{Name: "milk", Amount: ptr(3), Unit: "l"}},
		{"no amount", domain.GroceryItemFields{ClearAmount: true, Amount: ptr(3)}, domain.GroceryItemEdit{Name: "milk", Unit: "l"}},
		{"no unit", domain.GroceryItemFields{Unit: &none}, domain.GroceryItemEdit{Name: "milk", Amount: ptr(2)}},
		{"a text, which wins", domain.GroceryItemFields{Text: &text, Name: &name}, domain.GroceryItemEdit{Name: "oats", Amount: ptr(500), Unit: "g"}},
	} {
		if got := domain.ChangedGroceryItem(item, tt.change); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %#v, want %#v", tt.name, got, tt.want)
		}
	}
}
