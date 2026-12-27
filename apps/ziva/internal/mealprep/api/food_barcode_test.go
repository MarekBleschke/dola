package api_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestAScannedBarcodeLeadsToMyFoodThenTheCatalogThenNothing(t *testing.T) {
	foods := serveFoodsWithCatalog(t, testCatalog(t))
	foods.Post("/foods", oatsDraft) // barcode 5900259000002

	mine := foods.Get("/food-barcodes/5900259000002")
	if want := `{"barcode":"05900259000002","source":"food","food":{"id":1,"revision":1,"name":"Płatki owsiane"`; mine.Code != http.StatusOK || !strings.HasPrefix(mine.Body.String(), want) {
		t.Errorf("my food = %d %s, want it to start %s", mine.Code, mine.Body, want)
	}

	catalog := foods.Get("/food-barcodes/5901234123457")
	want := `{"barcode":"05901234123457","source":"catalog","product":{"key":"off:5901234123457","name":"Ser żółty Gouda","foodName":"Ser żółty Gouda (Mlekovita)","brand":"Mlekovita","basis":"g","macros":{"calories":350,"protein":26,"carbs":1,"fat":27},"barcode":"05901234123457","servingSize":"1 plaster (20 g)","portions":[{"name":"porcja","amount":20}]}}` + "\n"
	if catalog.Code != http.StatusOK || catalog.Body.String() != want {
		t.Errorf("catalog = %d %s, want %s", catalog.Code, catalog.Body, want)
	}

	incomplete := foods.Get("/food-barcodes/5900000000028")
	if !strings.Contains(incomplete.Body.String(), `"source":"catalog"`) || !strings.Contains(incomplete.Body.String(), `"incomplete":true`) {
		t.Errorf("incomplete = %d %s, want a catalog product marked incomplete", incomplete.Code, incomplete.Body)
	}

	nobody := foods.Get("/food-barcodes/5900000000099")
	if want := `{"barcode":"05900000000099","source":"none"}` + "\n"; nobody.Code != http.StatusOK || nobody.Body.String() != want {
		t.Errorf("unknown = %d %s, want %s", nobody.Code, nobody.Body, want)
	}
}

func TestAScannedBarcodeWithoutACatalogOrNotABarcodeAtAll(t *testing.T) {
	foods := serveFoodsWithCatalog(t, filepath.Join(t.TempDir(), "catalog.sqlite"))

	nobody := foods.Get("/food-barcodes/5900000000099")
	if want := `{"barcode":"05900000000099","source":"none"}` + "\n"; nobody.Code != http.StatusOK || nobody.Body.String() != want {
		t.Errorf("no Catalog = %d %s, want %s", nobody.Code, nobody.Body, want)
	}
	if response := foods.Get("/food-barcodes/123"); response.Code != http.StatusUnprocessableEntity {
		t.Errorf("short code = %d %s, want 422", response.Code, response.Body)
	}
}
