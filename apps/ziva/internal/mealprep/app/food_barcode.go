package app

import (
	"context"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// ScannedBarcode is what a scanned or typed barcode leads to.
type ScannedBarcode struct {
	// Barcode is the code as a GTIN-14, what a new food would store.
	Barcode string
	// Food is the user's own food with that barcode, if there is one. Then
	// Product is not looked up.
	Food *domain.Food
	// Product is the Catalog's best product with that barcode, complete or
	// not, when no food has it.
	Product *domain.CatalogProduct
}

// ByBarcode resolves a scanned barcode: the user's food that has it, else the
// Catalog's product, else neither. It returns domain.ErrNotABarcode for a code
// that isn't 8 to 14 digits.
func (f *Foods) ByBarcode(ctx context.Context, code string) (ScannedBarcode, error) {
	gtin, err := domain.NormalizeGTIN(code)
	if err != nil {
		return ScannedBarcode{}, err
	}
	found := ScannedBarcode{Barcode: gtin.GTIN14}
	mine, ok, err := f.store.FoodByBarcode(ctx, gtin.GTIN14)
	if err != nil {
		return ScannedBarcode{}, err
	}
	if ok {
		found.Food = &mine
		return found, nil
	}
	product, ok, err := f.catalog.ProductByBarcode(ctx, gtin.GTIN14)
	if err != nil {
		return ScannedBarcode{}, err
	}
	if ok {
		found.Product = &product
	}
	return found, nil
}
