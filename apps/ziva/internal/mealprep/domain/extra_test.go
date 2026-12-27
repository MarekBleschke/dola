package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestExtraParsePreservesAbsentAndExplicitAmounts(t *testing.T) {
	for _, tt := range []struct {
		line, name, unit string
		amount           *float64
	}{
		{"dish soap", "dish soap", "", nil},
		{"1 milk", "milk", "", ptr(1)},
		{"1kg milk", "milk", "kg", ptr(1)},
		{"2x lemons", "lemons", "", ptr(2)},
		{"1.2.3 milk", "1.2.3 milk", "", nil},
		{"500 ml milk", "ml milk", "", ptr(500)},
		{"1 1/2 cup flour", "1 1/2 cup flour", "", nil},
		{"½ cup sugar", "½ cup sugar", "", nil},
	} {
		got := domain.ParseExtra(tt.line)
		if got.Name != tt.name || got.Unit != tt.unit || (got.Amount == nil) != (tt.amount == nil) || (got.Amount != nil && *got.Amount != *tt.amount) {
			t.Errorf("%q: %#v", tt.line, got)
		}
	}
}
func ptr(n float64) *float64 { return &n }
