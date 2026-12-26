package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// ErrCatalogProductNotFound says the Catalog has no such product, or there is
// no Catalog.
var ErrCatalogProductNotFound = errors.New("catalog product not found")

// ErrCatalogProductIncomplete says the Catalog lacks one of the product's four
// macros, so it can't become a food as it is.
var ErrCatalogProductIncomplete = errors.New("catalog product lacks macros")

// CatalogResults is how many Catalog products one search returns at most.
const CatalogResults = 20

// minCatalogQuery is the fewest letters or digits worth searching the Catalog
// for: one letter matches far too much of it.
const minCatalogQuery = 2

// FoodSearch is what a search for foods found: the user's own foods first,
// then Catalog products not yet copied into them.
type FoodSearch struct {
	Foods   []domain.Food
	Catalog []domain.CatalogProduct
	// CatalogInstalled is false when there is no Catalog to search.
	CatalogInstalled bool
}

// Find searches the user's foods and the Catalog for query. The Catalog is
// searched only for two letters or more. Products copied into a food, or whose
// barcode a food already has, are left out, since that food is the user's copy
// of them. The copy of a basic food found by a word the copy's name lacks, such
// as "jaja" for "Jajko", is listed with the user's foods in its place.
func (f *Foods) Find(ctx context.Context, query string) (FoodSearch, error) {
	all, err := f.store.ListFoods(ctx)
	if err != nil {
		return FoodSearch{}, err
	}
	copied, barcodes := map[string]bool{}, map[string]bool{}
	for _, food := range all {
		copied[food.CatalogKey] = true
		barcodes[food.Barcode] = true
	}
	limit := CatalogResults
	if searchLength(query) < minCatalogQuery {
		limit = 0 // still says whether there is a Catalog
	}
	products, installed, err := f.catalog.Search(ctx, query, limit)
	if err != nil {
		return FoodSearch{}, err
	}
	basics := map[string]bool{}
	for _, p := range products {
		if p.Basic != nil {
			basics[p.Key] = true
		}
	}
	mine := f.filtered(all, func(food domain.Food) bool {
		return basics[food.CatalogKey] || domain.NameMatches(food.Name, query)
	})
	products = slices.DeleteFunc(products, func(p domain.CatalogProduct) bool {
		return copied[p.Key] || p.Barcode != "" && barcodes[p.Barcode]
	})
	products = products[:min(limit, len(products))]
	return FoodSearch{Foods: mine, Catalog: products, CatalogInstalled: installed}, nil
}

// searchLength counts the letters and digits in query.
func searchLength(query string) int {
	n := 0
	for _, r := range strings.TrimSpace(query) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}
