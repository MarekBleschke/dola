package app_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
)

// fakeCatalog finds its products by NameMatches, in their order. A nil
// fakeCatalog is no Catalog.
type fakeCatalog struct {
	products []domain.CatalogProduct
	searched []string
	// also holds another word each product, by key, is found by.
	also map[string]string
}

func (c *fakeCatalog) Search(_ context.Context, query string, limit int) ([]domain.CatalogProduct, bool, error) {
	if c == nil {
		return []domain.CatalogProduct{}, false, nil
	}
	c.searched = append(c.searched, query)
	found := []domain.CatalogProduct{}
	for _, p := range c.products {
		if p.Complete && domain.NameMatches(p.Name+" "+c.also[p.Key], query) && (len(found) < limit || limit > 0 && p.Basic != nil) {
			found = append(found, p)
		}
	}
	return found, true, nil
}

func (c *fakeCatalog) Product(_ context.Context, key string) (domain.CatalogProduct, bool, error) {
	if c == nil {
		return domain.CatalogProduct{}, false, nil
	}
	at := slices.IndexFunc(c.products, func(p domain.CatalogProduct) bool { return p.Key == key })
	if at < 0 {
		return domain.CatalogProduct{}, false, nil
	}
	return c.products[at], true, nil
}

// ProductByBarcode finds a product by its GTIN-14 only; the real adapter
// also reads other spellings of it.
func (c *fakeCatalog) ProductByBarcode(_ context.Context, code string) (domain.CatalogProduct, bool, error) {
	if c == nil {
		return domain.CatalogProduct{}, false, nil
	}
	at := slices.IndexFunc(c.products, func(p domain.CatalogProduct) bool { return p.Barcode == code })
	if at < 0 {
		return domain.CatalogProduct{}, false, nil
	}
	return c.products[at], true, nil
}

func newFoodsWithCatalog(t *testing.T, catalog *fakeCatalog, mine ...domain.Food) (*app.Foods, *fakeFoodStore) {
	t.Helper()
	compare, err := collation.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeFoodStore{}
	for _, f := range mine {
		store.nextID++
		f.ID = store.nextID
		store.foods = append(store.foods, f)
	}
	return app.NewFoods(store, catalog, nil, compare), store
}

func gouda() domain.CatalogProduct {
	return domain.CatalogProduct{
		Key: "off:5901234123457", Name: "Ser żółty Gouda", Brand: "Mlekovita",
		Macros: domain.Macros{Calories: 350, Protein: 26, Carbs: 1, Fat: 27}, Complete: true,
		Barcode: "05901234123457", ServingSize: "1 plaster (20 g)",
	}
}

func productNames(products []domain.CatalogProduct) []string {
	var result []string
	for _, p := range products {
		result = append(result, p.Name)
	}
	return result
}

func TestFindingFoodsListsMyFoodsThenTheCatalog(t *testing.T) {
	edam := domain.CatalogProduct{Key: "off:1", Name: "Ser żółty Edam", Complete: true, Macros: domain.Macros{Calories: 330}}
	foods, _ := newFoodsWithCatalog(t, &fakeCatalog{products: []domain.CatalogProduct{gouda(), edam}}, food("Ser żółty mój"), food("Mleko"))

	found, err := foods.Find(t.Context(), "zolty ser")
	if err != nil {
		t.Fatal(err)
	}
	if got := foodNames(found.Foods); !reflect.DeepEqual(got, []string{"Ser żółty mój"}) {
		t.Errorf("Foods = %q", got)
	}
	if got := productNames(found.Catalog); !reflect.DeepEqual(got, []string{"Ser żółty Gouda", "Ser żółty Edam"}) {
		t.Errorf("Catalog = %q", got)
	}
	if !found.CatalogInstalled {
		t.Error("CatalogInstalled = false")
	}
}

func TestFindingFoodsLeavesOutCatalogProductsAlreadyCopied(t *testing.T) {
	mine := food("My gouda")
	mine.Barcode = "05901234123457"
	foods, _ := newFoodsWithCatalog(t, &fakeCatalog{products: []domain.CatalogProduct{gouda()}}, mine)

	found, err := foods.Find(t.Context(), "gouda")
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Catalog) != 0 {
		t.Errorf("Catalog = %q, want the copied product left out", productNames(found.Catalog))
	}
}

func TestFindingFoodsSearchesTheCatalogOnlyForTwoLettersOrMore(t *testing.T) {
	catalog := &fakeCatalog{products: []domain.CatalogProduct{gouda()}}
	foods, _ := newFoodsWithCatalog(t, catalog, food("Ser"))

	for _, query := range []string{"", " s ", "ł"} {
		found, err := foods.Find(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		if len(found.Catalog) != 0 || !found.CatalogInstalled {
			t.Errorf("Find(%q) = %+v, want no Catalog results but an installed Catalog", query, found)
		}
	}
	if found, _ := foods.Find(t.Context(), "se"); len(found.Catalog) != 1 {
		t.Errorf("Find(\"se\") Catalog = %q, want the gouda", productNames(found.Catalog))
	}
}

func TestWithoutACatalogFindingCoversOnlyMyFoods(t *testing.T) {
	foods, _ := newFoodsWithCatalog(t, nil, food("Ser żółty mój"))

	found, err := foods.Find(t.Context(), "ser")
	if err != nil {
		t.Fatal(err)
	}
	if found.CatalogInstalled || len(found.Catalog) != 0 || len(found.Foods) != 1 {
		t.Errorf("Find() = %+v, want my food and no Catalog", found)
	}
}

func TestFindingAUsedBasicFoodByAnotherOfItsWordsListsMyCopy(t *testing.T) {
	egg := domain.CatalogProduct{Key: "basic:jajko", Name: "Jajko", Complete: true, Basic: &domain.BasicMeasures{Basis: domain.BasisGrams}}
	mine := food("Moje z targu")
	mine.CatalogKey = egg.Key
	catalog := &fakeCatalog{products: []domain.CatalogProduct{egg}, also: map[string]string{egg.Key: "jaja"}}
	foods, _ := newFoodsWithCatalog(t, catalog, mine, food("Jajecznica"), food("Mleko"))

	found, err := foods.Find(t.Context(), "jaj")
	if err != nil {
		t.Fatal(err)
	}
	if got := foodNames(found.Foods); !reflect.DeepEqual(got, []string{"Jajecznica", "Moje z targu"}) || len(found.Catalog) != 0 {
		t.Errorf("Foods = %q and Catalog = %q, want my two egg foods only", got, productNames(found.Catalog))
	}
}

func TestFindingAUsedBasicFoodListsMyCopyHoweverManyBasicFoodsMatch(t *testing.T) {
	catalog := &fakeCatalog{also: map[string]string{"basic:bob": "gotowany"}}
	for range app.CatalogResults {
		catalog.products = append(catalog.products, domain.CatalogProduct{Key: "basic:x", Name: "Gotowane", Complete: true, Basic: &domain.BasicMeasures{}})
	}
	catalog.products = append(catalog.products,
		domain.CatalogProduct{Key: "basic:bob", Name: "Bób", Complete: true, Basic: &domain.BasicMeasures{}},
		domain.CatalogProduct{Key: "basic:y", Name: "Gotowane", Complete: true, Basic: &domain.BasicMeasures{}})
	mine := food("Bób")
	mine.CatalogKey = "basic:bob"
	foods, _ := newFoodsWithCatalog(t, catalog, mine)

	found, err := foods.Find(t.Context(), "gotowan")
	if err != nil {
		t.Fatal(err)
	}
	if got := foodNames(found.Foods); !reflect.DeepEqual(got, []string{"Bób"}) || len(found.Catalog) != app.CatalogResults {
		t.Errorf("Foods = %q with %d Catalog products, want my Bób with %d", got, len(found.Catalog), app.CatalogResults)
	}
}
