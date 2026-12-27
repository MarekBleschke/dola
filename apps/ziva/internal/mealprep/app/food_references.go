package app

import (
	"context"
	"errors"
	"strings"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// FoodReference names the Food something counts as, before it is saved: one
// of the user's Foods by id, a Catalog product by key, or a new Food. The zero
// value names none.
type FoodReference struct {
	// ID names one of the user's Foods.
	ID domain.FoodID
	// CatalogKey names a Catalog product, which becomes a Food when resolved.
	CatalogKey string
	// New describes a Food to create when resolved, such as a custom
	// ingredient's, or is nil.
	New *NewFood
}

// NewFood is a Food described where it is used, rather than in the Food
// library. Resolving it always creates a Food, even when one of that name
// exists.
type NewFood struct {
	Name  string
	Basis domain.Basis
	// Macros are per 100 of the basis unit.
	Macros domain.Macros
	// Portion is a named measure in the basis unit, such as the grams in one
	// of a custom ingredient's unit, or nil.
	Portion *domain.Portion
}

// IsZero reports whether the reference names no Food.
func (r FoodReference) IsZero() bool {
	return r.ID == 0 && r.CatalogKey == "" && r.New == nil
}

// Ambiguous reports whether the reference names more than one Food.
func (r FoodReference) Ambiguous() bool {
	named := 0
	for _, set := range []bool{r.ID != 0, r.CatalogKey != "", r.New != nil} {
		if set {
			named++
		}
	}
	return named > 1
}

func (n NewFood) food() domain.Food {
	food := domain.Food{Name: n.Name, Basis: n.Basis, Macros: n.Macros}
	if n.Portion != nil {
		food.Portions = []domain.Portion{*n.Portion}
	}
	return food
}

// newFoodProblems returns err with its locations as paths into a NewFood,
// which has one portion where a Food has a list.
func newFoodProblems(err error) error {
	var invalid *InvalidFoodError
	if !errors.As(err, &invalid) {
		return err
	}
	problems := make([]diagnostics.Diagnostic[string], 0, len(invalid.Problems))
	for _, problem := range invalid.Problems {
		if rest, found := strings.CutPrefix(problem.Location, "portions[0]"); found {
			problem.Location = "portion" + rest
		}
		problems = append(problems, problem)
	}
	return &InvalidFoodError{Problems: problems}
}

// FoodResolver turns a food reference into a stored Food.
type FoodResolver interface {
	// Resolve returns the Food ref names, creating it when it is a new Food or
	// a Catalog product not copied before. It returns ErrFoodNotFound,
	// ErrCatalogProductNotFound, ErrCatalogProductIncomplete, or an
	// *InvalidFoodError locating a new Food's problems in its NewFood.
	Resolve(ctx context.Context, ref FoodReference) (domain.Food, error)
}

// Transactions runs work as one, so that what it stores is stored whole or not
// at all. Work inside a transaction already joins it.
type Transactions interface {
	InTransaction(ctx context.Context, work func(ctx context.Context) error) error
}

var _ FoodResolver = (*Foods)(nil)

// Resolve returns the Food ref names. A new Food is always created. A Catalog
// product is copied into a new Food the first time, and that Food is returned
// every time after, even when the Catalog has changed since. A copy whose
// barcode another Food has already leaves the barcode out. Run it in the
// transaction of the save that uses the Food, so that a save that fails leaves
// no Food behind.
func (f *Foods) Resolve(ctx context.Context, ref FoodReference) (domain.Food, error) {
	if ref.New != nil {
		food, err := f.create(ctx, ref.New.food())
		return food, newFoodProblems(err)
	}
	if ref.CatalogKey == "" {
		return f.store.Food(ctx, ref.ID)
	}
	copied, found, err := f.store.FoodByCatalogKey(ctx, ref.CatalogKey)
	if err != nil || found {
		return copied, err
	}
	product, found, err := f.catalog.Product(ctx, ref.CatalogKey)
	if err != nil {
		return domain.Food{}, err
	}
	if !found {
		return domain.Food{}, ErrCatalogProductNotFound
	}
	if !product.Complete {
		return domain.Food{}, ErrCatalogProductIncomplete
	}
	food := product.Food()
	if food.Barcode != "" {
		_, taken, err := f.store.FoodByBarcode(ctx, food.Barcode)
		if err != nil {
			return domain.Food{}, err
		}
		if taken {
			food.Barcode = ""
		}
	}
	return f.create(ctx, food)
}
