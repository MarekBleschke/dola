package app_test

import (
	"errors"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestAScannedBarcodeFindsMyFoodBeforeTheCatalog(t *testing.T) {
	mine := food("My gouda")
	mine.Barcode = "05901234123457"
	foods, _ := newFoodsWithCatalog(t, &fakeCatalog{products: []domain.CatalogProduct{gouda()}}, mine)

	// An EAN-13 reading finds the food stored under the GTIN-14.
	found, err := foods.ByBarcode(t.Context(), "5901234123457")
	if err != nil {
		t.Fatal(err)
	}
	if found.Food == nil || found.Food.Name != "My gouda" || found.Product != nil || found.Barcode != "05901234123457" {
		t.Errorf("ByBarcode() = %+v, want my food only", found)
	}
}

func TestAScannedBarcodeFallsBackToTheCatalog(t *testing.T) {
	foods, store := newFoodsWithCatalog(t, &fakeCatalog{products: []domain.CatalogProduct{gouda()}})

	found, err := foods.ByBarcode(t.Context(), "5901234123457")
	if err != nil {
		t.Fatal(err)
	}
	if found.Food != nil || found.Product == nil || found.Product.Key != "off:5901234123457" || len(store.foods) != 0 {
		t.Errorf("ByBarcode() = %+v, stored %d foods; want the product, nothing copied yet", found, len(store.foods))
	}
}

func TestAScannedBarcodeNobodyKnowsIsReportedWithItsGTIN(t *testing.T) {
	for name, catalog := range map[string]*fakeCatalog{"empty Catalog": {}, "no Catalog": nil} {
		foods, _ := newFoodsWithCatalog(t, catalog)

		found, err := foods.ByBarcode(t.Context(), "5900000000099")
		if err != nil {
			t.Fatal(err)
		}
		if found.Food != nil || found.Product != nil || found.Barcode != "05900000000099" {
			t.Errorf("%s: ByBarcode() = %+v, want only the barcode", name, found)
		}
	}
}

func TestAScannedCodeThatIsNotABarcodeIsRefused(t *testing.T) {
	foods, _ := newFoodsWithCatalog(t, nil)

	if _, err := foods.ByBarcode(t.Context(), "123"); !errors.Is(err, domain.ErrNotABarcode) {
		t.Errorf("ByBarcode(123) error = %v, want ErrNotABarcode", err)
	}
}
