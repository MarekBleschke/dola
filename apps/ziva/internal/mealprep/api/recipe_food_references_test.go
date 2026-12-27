package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

// serveMealPrepWithCatalog serves recipes and foods over a fresh database and
// the fixture Catalog, wired as the server wires them.
func serveMealPrepWithCatalog(t *testing.T) humatest.TestAPI {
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
	products := catalog.Open(testCatalog(t))
	t.Cleanup(func() { _ = products.Close() })
	_, testAPI := humatest.New(t)
	foods := app.NewFoods(store.NewFoods(db), products, nil, compare)
	mealTypes := store.NewMealTypes(db)
	api.Register(testAPI,
		app.NewMealTypes(mealTypes),
		app.NewRecipes(store.NewRecipes(db), foods, store.NewIngredientLinks(db), store.NewTransactions(db), nil, compare),
		app.NewPlans(store.NewPlans(db), mealTypes, store.NewTransactions(db), nil, compare, time.Now))
	api.RegisterFoods(testAPI, foods)
	return testAPI
}

func foodCount(t *testing.T, testAPI humatest.TestAPI) int {
	t.Helper()
	var foods []map[string]any
	if err := json.Unmarshal(testAPI.Get("/foods").Body.Bytes(), &foods); err != nil {
		t.Fatal(err)
	}
	return len(foods)
}

func TestSavingAnIngredientWithACatalogKeyCopiesTheProductIntoOneFood(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)

	created := testAPI.Post("/recipes", map[string]any{
		"name": "Owsianka",
		"ingredients": []map[string]any{
			{"amount": 60, "unit": "g", "name": "Płatki owsiane górskie (Melvit)", "catalogKey": "off:5900000000004"},
		},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body)
	}
	want := `"ingredients":[{"amount":60,"unit":"g","name":"Płatki owsiane górskie (Melvit)","food":{"id":1,"name":"Płatki owsiane górskie (Melvit)","basis":"g","macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7},"portions":[{"name":"porcja","amount":40}]},"counted":true}]`
	if got := created.Body.String(); !strings.Contains(got, want) {
		t.Errorf("body = %s, want it to contain %s", got, want)
	}
	if got := foodCount(t, testAPI); got != 1 {
		t.Errorf("foods = %d, want 1", got)
	}
}

// oatsWithoutBarcode is a generic Catalog product, which only its key tells
// apart.
const oatsWithoutBarcode = "usda_sr_legacy:173904"

func TestACatalogProductFoundSaysTheNameItsFoodWouldHave(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)

	search := testAPI.Get("/food-search?q=platki%20gorskie").Body.String()

	want := `"name":"Płatki owsiane górskie","foodName":"Płatki owsiane górskie (Melvit)","brand":"Melvit"`
	if !strings.Contains(search, want) {
		t.Errorf("search = %s, want it to contain %s", search, want)
	}
}

func TestSavingAgainOrInAnotherRecipeReusesTheFoodCopiedFromAProduct(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)
	porridge := map[string]any{
		"name":        "Owsianka",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats, raw", "catalogKey": oatsWithoutBarcode}},
	}
	created := testAPI.Post("/recipes", porridge)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body)
	}

	porridge["revision"] = 1
	if saved := testAPI.Put("/recipes/1", porridge); saved.Code != http.StatusOK {
		t.Fatalf("save again = %d %s", saved.Code, saved.Body)
	}
	other := testAPI.Post("/recipes", map[string]any{
		"name":        "Granola",
		"ingredients": []map[string]any{{"amount": 200, "unit": "g", "name": "oats", "catalogKey": oatsWithoutBarcode}},
	})

	want := `"food":{"id":1,"name":"Oats, raw","basis":"g","macros":{"calories":379,"protein":13.2,"carbs":67.7,"fat":6.5},"portions":[]}`
	if other.Code != http.StatusCreated || !strings.Contains(other.Body.String(), want) {
		t.Errorf("other recipe = %d %s, want it to contain %s", other.Code, other.Body, want)
	}
	if got := foodCount(t, testAPI); got != 1 {
		t.Errorf("foods = %d, want 1", got)
	}
}

func TestOnceSavedAProductIsFoundAsMyFoodAlone(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)
	testAPI.Post("/recipes", map[string]any{
		"name":        "Owsianka",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats, raw", "catalogKey": oatsWithoutBarcode}},
	})

	search := testAPI.Get("/food-search?q=oats%20raw").Body.String()

	want := `{"catalogInstalled":true,"results":[{"source":"food","food":{"id":1,"revision":1,"name":"Oats, raw","basis":"g","fromCatalog":true,"macros":{"calories":379,"protein":13.2,"carbs":67.7,"fat":6.5},"portions":[]}}]}` + "\n"
	if search != want {
		t.Errorf("search = %s, want %s", search, want)
	}
}

func TestSavesAtTheSameTimeAllLandAndShareTheCopy(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)
	const saves = 20
	codes := make(chan int, saves)
	for i := range saves {
		go func() {
			codes <- testAPI.Post("/recipes", map[string]any{
				"name":        fmt.Sprintf("Owsianka %d", i),
				"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats, raw", "catalogKey": oatsWithoutBarcode}},
			}).Code
		}()
	}
	for range saves {
		if code := <-codes; code != http.StatusCreated {
			t.Errorf("save = %d, want 201", code)
		}
	}
	if got := foodCount(t, testAPI); got != 1 {
		t.Errorf("foods = %d, want 1", got)
	}
}

func TestASaveThatFailsCopiesNoProduct(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)

	refused := testAPI.Post("/recipes", map[string]any{
		"name": "Owsianka",
		"ingredients": []map[string]any{
			{"amount": 60, "unit": "g", "name": "Oats, raw", "catalogKey": oatsWithoutBarcode},
			{"amount": 0, "name": "milk"},
		},
	})

	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("create = %d %s, want 422", refused.Code, refused.Body)
	}
	if got := foodCount(t, testAPI); got != 0 {
		t.Errorf("foods = %d, want none", got)
	}
}

func TestAProductTheCatalogLacksOrCantCountIsAProblemAtTheIngredient(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)

	refused := testAPI.Post("/recipes", map[string]any{
		"name": "Kanapka",
		"ingredients": []map[string]any{
			{"amount": 1, "name": "gone", "catalogKey": "off:404"},
			{"amount": 2, "name": "Ser żółty plastry", "catalogKey": "off:5900000000028"},
		},
	})

	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("create = %d %s, want 422", refused.Code, refused.Body)
	}
	for _, want := range []string{
		`{"message":"The Catalog no longer has this product. Search for it again.","location":"ingredients[0].catalogKey"}`,
		`{"message":"The Catalog lacks some of this product's macros, so it can't be counted.","location":"ingredients[1].catalogKey"}`,
	} {
		if got := refused.Body.String(); !strings.Contains(got, want) {
			t.Errorf("body = %s, want it to contain %s", got, want)
		}
	}
}

func TestTheNameOfAnIngredientFromTheCatalogRemembersItsFood(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)
	testAPI.Post("/recipes", map[string]any{
		"name":        "Owsianka",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats, raw", "catalogKey": oatsWithoutBarcode}},
	})

	typed := testAPI.Post("/recipes", map[string]any{
		"name":        "Granola",
		"ingredients": []map[string]any{{"amount": 200, "unit": "g", "name": "oats, raw"}},
	})

	want := `"food":{"id":1,"name":"Oats, raw","basis":"g","macros":{"calories":379,"protein":13.2,"carbs":67.7,"fat":6.5},"portions":[]}`
	if typed.Code != http.StatusCreated || !strings.Contains(typed.Body.String(), want) {
		t.Errorf("typed recipe = %d %s, want it to contain %s", typed.Code, typed.Body, want)
	}
}

func TestTheFoodLibraryMarksFoodsCopiedFromTheCatalog(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)
	testAPI.Post("/recipes", map[string]any{
		"name":        "Owsianka",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats, raw", "catalogKey": oatsWithoutBarcode}},
	})
	testAPI.Post("/foods", map[string]any{"name": "Mine", "basis": "g", "macros": map[string]any{"calories": 100, "protein": 1, "carbs": 1, "fat": 1}})

	foods := testAPI.Get("/foods").Body.String()

	if want := `"name":"Oats, raw","basis":"g","fromCatalog":true`; !strings.Contains(foods, want) {
		t.Errorf("foods = %s, want it to contain %s", foods, want)
	}
	if !strings.Contains(foods, `"name":"Mine","basis":"g","macros"`) {
		t.Errorf("foods = %s, want Mine without fromCatalog", foods)
	}
}
