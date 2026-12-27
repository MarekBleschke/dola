package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// ErrFoodNotFound says the food doesn't exist.
var ErrFoodNotFound = errors.New("food not found")

// ErrStaleFood says the food was saved since the revision a save started from.
var ErrStaleFood = errors.New("food changed since this revision")

// ErrFoodBarcodeTaken says another food already has the barcode.
var ErrFoodBarcodeTaken = errors.New("another food already has this barcode")

// InvalidFoodError rejects a food, listing every problem in it. Locations are
// paths into the submitted document, such as portions[1].name.
type InvalidFoodError struct {
	Problems []diagnostics.Diagnostic[string]
}

func (e *InvalidFoodError) Error() string {
	return fmt.Sprintf("invalid food: %d problems", len(e.Problems))
}

// FoodStore is the storage port for foods.
type FoodStore interface {
	// ListFoods returns every food in no particular order, never nil.
	ListFoods(ctx context.Context) ([]domain.Food, error)
	// Food returns one food, or ErrFoodNotFound.
	Food(ctx context.Context, id domain.FoodID) (domain.Food, error)
	// FoodByBarcode returns the food with that GTIN-14, reporting false when no
	// food has it.
	FoodByBarcode(ctx context.Context, gtin14 string) (domain.Food, bool, error)
	// FoodByCatalogKey returns the food copied from the Catalog product with
	// that key, reporting false when no food was.
	FoodByCatalogKey(ctx context.Context, key string) (domain.Food, bool, error)
	// CreateFood stores a new food under a new id. It returns
	// ErrFoodBarcodeTaken if the storage itself refuses the barcode.
	CreateFood(ctx context.Context, food domain.Food) (domain.Food, error)
	// UpdateFood replaces the food with food's id, its portions included, if it's
	// still at revision, comparing and replacing in one step. It returns
	// ErrStaleFood if it isn't, or ErrFoodNotFound or ErrFoodBarcodeTaken.
	UpdateFood(ctx context.Context, food domain.Food, revision int64) (domain.Food, error)
	// RecipesUsingFood counts the recipes with an ingredient linked to the
	// food, or returns ErrFoodNotFound.
	RecipesUsingFood(ctx context.Context, id domain.FoodID) (int, error)
	// DeleteFood removes a food, its portions and its remembered links, and
	// unlinks the ingredients linked to it, keeping their names. It returns how
	// many recipes those were in, or ErrFoodNotFound.
	DeleteFood(ctx context.Context, id domain.FoodID) (int, error)
}

// Foods holds the use cases for the user's own foods and for copying them out
// of the Catalog.
type Foods struct {
	store   FoodStore
	catalog Catalog
	keys    *requestkeys.Keys
	compare domain.CompareNames
}

// NewFoods returns the food use cases over store and catalog. Creates are
// remembered in keys, and names sort by compare.
func NewFoods(store FoodStore, catalog Catalog, keys *requestkeys.Keys, compare domain.CompareNames) *Foods {
	return &Foods{store: store, catalog: catalog, keys: keys, compare: compare}
}

// Search returns the foods whose names match query, every word of it as a
// prefix and ignoring case and diacritics, sorted by name. An empty query
// returns every food.
func (f *Foods) Search(ctx context.Context, query string) ([]domain.Food, error) {
	all, err := f.store.ListFoods(ctx)
	if err != nil {
		return nil, err
	}
	return f.matching(all, query), nil
}

// matching returns the foods among all whose names match query, sorted by
// name.
func (f *Foods) matching(all []domain.Food, query string) []domain.Food {
	return f.filtered(all, func(food domain.Food) bool { return domain.NameMatches(food.Name, query) })
}

// filtered returns the foods of all that wanted says yes to, sorted by name.
func (f *Foods) filtered(all []domain.Food, wanted func(domain.Food) bool) []domain.Food {
	found := slices.DeleteFunc(slices.Clone(all), func(food domain.Food) bool { return !wanted(food) })
	slices.SortFunc(found, func(a, b domain.Food) int {
		return cmp.Or(f.compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return found
}

// Get returns one food.
func (f *Foods) Get(ctx context.Context, id domain.FoodID) (domain.Food, error) {
	return f.store.Food(ctx, id)
}

// Create checks draft and stores it as a new food. Repeated under the same key,
// it returns the food made the first time.
func (f *Foods) Create(ctx context.Context, key requestkeys.Key, draft domain.Food) (domain.Food, error) {
	return requestkeys.Do(ctx, f.keys, key, requestkeys.Change[domain.Food]{
		Operation: "create-food",
		Content:   draft,
		Make: func(ctx context.Context) (domain.Food, []int64, error) {
			food, err := f.create(ctx, draft)
			return food, []int64{int64(food.ID)}, err
		},
		Read: func(ctx context.Context, made []int64) (domain.Food, error) {
			food, err := f.store.Food(ctx, domain.FoodID(made[0]))
			if errors.Is(err, ErrFoodNotFound) {
				return domain.Food{}, requestkeys.ErrResultDeleted
			}
			return food, err
		},
	})
}

func (f *Foods) create(ctx context.Context, draft domain.Food) (domain.Food, error) {
	food := draft.Tidied()
	food.ID = 0
	if err := f.check(ctx, food); err != nil {
		return domain.Food{}, err
	}
	return refuseTakenBarcode(f.store.CreateFood(ctx, food))
}

// Update checks draft and replaces the whole food with it, as long as the food is
// still at revision, the one the draft was edited from.
func (f *Foods) Update(ctx context.Context, id domain.FoodID, revision int64, draft domain.Food) (domain.Food, error) {
	// Staleness comes first, as there's no use fixing a draft of an old version.
	// The store compares again, for a save landing right after this read.
	current, err := f.store.Food(ctx, id)
	if err != nil {
		return domain.Food{}, err
	}
	if current.Revision != revision {
		return domain.Food{}, ErrStaleFood
	}
	food := draft.Tidied()
	food.ID = id
	if err := f.check(ctx, food); err != nil {
		return domain.Food{}, err
	}
	return refuseTakenBarcode(f.store.UpdateFood(ctx, food, revision))
}

// RecipesUsing counts the recipes that deleting the food would change: those
// with an ingredient linked to it.
func (f *Foods) RecipesUsing(ctx context.Context, id domain.FoodID) (int, error) {
	return f.store.RecipesUsingFood(ctx, id)
}

// Delete removes a food. Ingredients linked to it keep their names, unlinked,
// so their recipes' computed macros change. It returns how many recipes that
// was.
func (f *Foods) Delete(ctx context.Context, id domain.FoodID) (int, error) {
	return f.store.DeleteFood(ctx, id)
}

// check reports the food's own problems and a barcode another food has,
// naming that food.
func (f *Foods) check(ctx context.Context, food domain.Food) error {
	report := food.Validate()
	if !report.HasErrors() && food.Barcode != "" {
		other, found, err := f.store.FoodByBarcode(ctx, food.Barcode)
		if err != nil {
			return err
		}
		if found && other.ID != food.ID {
			report.Fail("barcode", other.Name+" already has this barcode.")
		}
	}
	if report.HasErrors() {
		return &InvalidFoodError{Problems: report.Errors()}
	}
	return nil
}

// refuseTakenBarcode reports a barcode the storage refused like any other
// problem, for a food that took it after the check.
func refuseTakenBarcode(food domain.Food, err error) (domain.Food, error) {
	if errors.Is(err, ErrFoodBarcodeTaken) {
		return domain.Food{}, &InvalidFoodError{Problems: []diagnostics.Diagnostic[string]{{
			Severity: diagnostics.Error, Location: "barcode", Message: "Another food already has this barcode.",
		}}}
	}
	return food, err
}
