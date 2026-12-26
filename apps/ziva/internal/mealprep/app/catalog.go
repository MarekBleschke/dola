package app

import (
	"context"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// Catalog is the port to the read-only Catalog that foods are copied out of.
// A Catalog that isn't installed finds nothing, which is not an error.
type Catalog interface {
	// Search returns at most limit complete products whose name or brand
	// starts with every word of query, ignoring case and diacritics: basic
	// foods first, also found by their other words, then products sold in
	// Poland. Every matching basic food is returned, even beyond limit, so that
	// the caller can list the user's copies of them. installed is false when there is no Catalog. An
	// empty query or a limit of 0 finds nothing but still reports installed.
	Search(ctx context.Context, query string, limit int) (products []domain.CatalogProduct, installed bool, err error)
	// Product returns the product with that key, reporting false when there is
	// none or no Catalog.
	Product(ctx context.Context, key string) (domain.CatalogProduct, bool, error)
	// ProductByBarcode returns the best product with that barcode in any of its
	// spellings (EAN-8, EAN-13, UPC-A, UPC-E or GTIN-14), complete or not,
	// reporting false when there is none or no Catalog.
	ProductByBarcode(ctx context.Context, code string) (domain.CatalogProduct, bool, error)
}
