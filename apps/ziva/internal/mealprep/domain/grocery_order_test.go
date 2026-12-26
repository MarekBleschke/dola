package domain_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// The device's applyMove is tested against the same cases, so the list it shows
// after a waiting move is the list the server makes of it.
func TestMovedGroceryOrderMatchesTheSharedCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/grocery_moves.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string
		Order []int64
		Moved []int64
		Place domain.GroceryMovePlace
		After int64
		Want  []int64
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := domain.MovedGroceryOrder(c.Order, c.Moved, c.Place, c.After); !slices.Equal(got, c.Want) {
			t.Errorf("%s: got %v, want %v", c.Name, got, c.Want)
		}
	}
}
