package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

var (
	// ErrCatalogProductNotFound says no Catalog product has that key.
	ErrCatalogProductNotFound = errors.New("no such Catalog product")
	// ErrCatalogProductIncomplete says a Catalog product lacks macros, so it
	// can't become a Food.
	ErrCatalogProductIncomplete = errors.New("the Catalog product's macros are incomplete")
)

// InvalidFoodError rejects a new Food, listing every problem in it. Locations
// are paths into the NewFood, such as name or portion.amount.
type InvalidFoodError struct {
	Problems []diagnostics.Diagnostic[string]
}

func (e *InvalidFoodError) Error() string {
	return fmt.Sprintf("invalid new food: %d problems", len(e.Problems))
}

// FoodReference names the Food a new food entry copies: one of the user's
// Foods by id, a Catalog product by key, or a new Food. Exactly one is set.
type FoodReference struct {
	ID         domain.FoodID
	CatalogKey string
	New        *NewFood
}

// NewFood is a Food described in intake, such as a custom food's: name, basis
// g or ml, macros per 100 of the basis, and an optional portion.
type NewFood struct {
	Name    string
	Basis   string
	Macros  domain.Macros
	Portion *domain.Portion
}

// named counts the Foods ref names.
func (r FoodReference) named() int {
	named := 0
	for _, set := range []bool{r.ID != 0, r.CatalogKey != "", r.New != nil} {
		if set {
			named++
		}
	}
	return named
}

// FoodResolver turns a Catalog product or a new Food into one of the user's
// Foods. Foods are meal prep's, so intake creates them only through it.
type FoodResolver interface {
	// WithFood runs use with the Food ref names, after creating it when ref is
	// a new Food or a Catalog product not copied before. The Food and what use
	// stores are stored in one transaction, which ctx passed to use carries:
	// when use fails, no Food is left behind. It returns use's error, or
	// ErrFoodNotFound, ErrCatalogProductNotFound, ErrCatalogProductIncomplete,
	// or an *InvalidFoodError.
	WithFood(ctx context.Context, ref FoodReference, use func(ctx context.Context, food domain.Food) error) error
}

// foodProblems reports what went wrong with an entry's Food at the field
// that names it, or returns false when err isn't about the Food.
func foodProblems(err error) (*diagnostics.Report[string], bool) {
	report := &diagnostics.Report[string]{}
	var invalid *InvalidFoodError
	switch {
	case errors.As(err, &invalid):
		for _, problem := range invalid.Problems {
			report.Fail("newFood."+problem.Location, problem.Message)
		}
	case errors.Is(err, ErrFoodNotFound):
		report.Fail("foodId", "Choose a food.")
	case errors.Is(err, ErrCatalogProductNotFound):
		report.Fail("catalogKey", "That product is no longer in the Catalog. Choose another.")
	case errors.Is(err, ErrCatalogProductIncomplete):
		report.Fail("catalogKey", "That product's macros are incomplete. Add it as a custom food instead.")
	default:
		return nil, false
	}
	return report, true
}
