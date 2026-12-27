package api_test

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

// serveFoodsWithCatalog serves foods over a fresh database and the Catalog at
// path, which may be missing.
func serveFoodsWithCatalog(t *testing.T, path string) humatest.TestAPI {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	compare, err := collation.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	products := catalog.Open(path)
	t.Cleanup(func() { _ = products.Close() })
	_, testAPI := humatest.New(t)
	api.RegisterFoods(testAPI, app.NewFoods(store.NewFoods(db), products, nil, compare))
	return testAPI
}

// testCatalog writes the Catalog adapter's test fixture to a file.
func testCatalog(t *testing.T) string {
	t.Helper()
	schema, err := os.ReadFile("../catalog/testdata/catalog.sql")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSearchingFoodsListsMyFoodsThenCatalogProductsEachMarkedWithItsSource(t *testing.T) {
	foods := serveFoodsWithCatalog(t, testCatalog(t))
	mine := map[string]any{"name": "Ser żółty domowy", "basis": "g", "macros": map[string]any{"calories": 300, "protein": 20, "carbs": 2, "fat": 24}}
	if response := foods.Post("/foods", mine); response.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", response.Code, response.Body)
	}

	response := foods.Get("/food-search?q=zolty%20gou")

	want := `{"catalogInstalled":true,"results":[` +
		`{"source":"catalog","product":{"key":"off:5901234123457","name":"Ser żółty Gouda","foodName":"Ser żółty Gouda (Mlekovita)","brand":"Mlekovita","basis":"g","macros":{"calories":350,"protein":26,"carbs":1,"fat":27},"barcode":"05901234123457","servingSize":"1 plaster (20 g)","portions":[{"name":"porcja","amount":20}]}},` +
		`{"source":"catalog","product":{"key":"off:4000000000001","name":"Żółty ser Gouda","foodName":"Żółty ser Gouda (Milbona)","brand":"Milbona","basis":"g","macros":{"calories":356,"protein":25,"carbs":0.1,"fat":28},"barcode":"04000000000001","portions":[]}}]}` + "\n"
	if response.Code != http.StatusOK || response.Body.String() != want {
		t.Errorf("search = %d %s, want %s", response.Code, response.Body, want)
	}

	response = foods.Get("/food-search?q=ser%20zol")
	wantFirst := `{"catalogInstalled":true,"results":[{"source":"food","food":{"id":1,"revision":1,"name":"Ser żółty domowy","basis":"g","macros":{"calories":300,"protein":20,"carbs":2,"fat":24},"portions":[]}},{"source":"catalog","product":{"key":"off:5901234123457"`
	if got := response.Body.String(); len(got) < len(wantFirst) || got[:len(wantFirst)] != wantFirst {
		t.Errorf("search = %s, want my food first, then the Catalog", got)
	}
}

func TestWithoutACatalogSearchCoversOnlyMyFoodsAndSaysSo(t *testing.T) {
	foods := serveFoodsWithCatalog(t, filepath.Join(t.TempDir(), "catalog.sqlite"))
	foods.Post("/foods", oatsDraft)

	response := foods.Get("/food-search?q=plat")

	want := `{"catalogInstalled":false,"results":[{"source":"food","food":{"id":1,"revision":1,"name":"Płatki owsiane","basis":"g","macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7},"barcode":"05900259000002","portions":[{"name":"łyżka","amount":10}]}}]}` + "\n"
	if response.Code != http.StatusOK || response.Body.String() != want {
		t.Errorf("search = %d %s, want %s", response.Code, response.Body, want)
	}
}

func TestTheFoodLibrarySearchLeavesOutTheCatalog(t *testing.T) {
	foods := serveFoodsWithCatalog(t, testCatalog(t))
	foods.Post("/foods", oatsDraft)

	if got := foods.Get("/foods?q=gouda").Body.String(); got != "[]\n" {
		t.Errorf("library search for a Catalog product = %s, want none", got)
	}
	got := foods.Get("/foods?q=plat").Body.String()
	want := `[{"id":1,"revision":1,"name":"Płatki owsiane","basis":"g","macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7},"barcode":"05900259000002","portions":[{"name":"łyżka","amount":10}]}]` + "\n"
	if got != want {
		t.Errorf("library search = %s, want only my food %s", got, want)
	}
}

func TestACatalogProductCantBeCopiedOnItsOwn(t *testing.T) {
	foods := serveFoodsWithCatalog(t, testCatalog(t))

	response := foods.Post("/foods/from-catalog", map[string]any{"key": "off:5900000000011"})

	if response.Code != http.StatusNotFound && response.Code != http.StatusMethodNotAllowed {
		t.Errorf("copy = %d %s, want no such operation", response.Code, response.Body)
	}
	if got := foods.Get("/foods").Body.String(); got != "[]\n" {
		t.Errorf("foods = %s, want none", got)
	}
}
