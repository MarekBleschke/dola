package catalog_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var _ app.Catalog = (*catalog.Catalog)(nil)

// fixture writes the tiny test Catalog to a file and returns its path.
func fixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	build(t, path, "")
	return path
}

// build writes the test Catalog to path, then runs extra SQL on it.
func build(t *testing.T, path, extra string) {
	t.Helper()
	schema, err := os.ReadFile("testdata/catalog.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(string(schema) + extra); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, path string) *catalog.Catalog {
	t.Helper()
	c := catalog.Open(path)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func names(products []domain.CatalogProduct) []string {
	found := []string{}
	for _, p := range products {
		found = append(found, p.Name)
	}
	return found
}

func search(t *testing.T, c *catalog.Catalog, query string) []string {
	t.Helper()
	products, installed, err := c.Search(t.Context(), query, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !installed {
		t.Fatal("Search reports no Catalog")
	}
	return names(products)
}

func TestSearchMatchesEveryWordAsAPrefixIgnoringDiacritics(t *testing.T) {
	c := open(t, fixture(t))
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"zolty", []string{"Ser żółty Gouda", "Żółty ser Gouda"}},
		{"ŻÓŁTY gou", []string{"Ser żółty Gouda", "Żółty ser Gouda"}},
		{"plat ows", []string{"Płatki owsiane górskie"}},
		{"laciate", []string{"Mleko łaciate 3,2%"}},
		{"mleko 3,2", []string{"Mleko łaciate 3,2%"}},
		{"melvit", []string{"Płatki owsiane górskie"}},
		{"oats", []string{"Oats, raw"}},
		{"oat bra", []string{"Oat bran"}},
		{"owsiane zolty", []string{}},
		{"  ", []string{}},
		{`"*)`, []string{}},
	} {
		if got := search(t, c, tt.query); !reflect.DeepEqual(got, tt.want) && !(len(got) == 0 && len(tt.want) == 0) {
			t.Errorf("Search(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}

func TestSearchRanksProductsSoldInPolandFirst(t *testing.T) {
	c := open(t, fixture(t))
	if got, want := search(t, c, "ser gouda"), []string{"Ser żółty Gouda", "Żółty ser Gouda"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Search = %q, want %q", got, want)
	}
}

// crowd adds products to the test Catalog: more "Bananowy" ones than a search
// ranks, then plain bananas after them.
const crowd = `
WITH RECURSIVE n(i) AS (SELECT 100 UNION ALL SELECT i + 1 FROM n WHERE i < 6100)
INSERT INTO products (id, source, source_id, name, brand, countries, kcal_100g, protein_100g, carbs_100g, fat_100g)
  SELECT i, 'off', i, 'Bananowy', NULL, 'en:poland', 50, 1, 10, 1 FROM n;
INSERT INTO products (id, source, source_id, name, brand, countries, kcal_100g, protein_100g, carbs_100g, fat_100g) VALUES
  (7001, 'off', '7001', 'Banan', NULL, 'en:germany', 89, 1.1, 23, 0.3),
  (7002, 'off', '7002', 'Sok banan', NULL, 'en:poland', 45, 0.3, 11, 0.1),
  (7003, 'off', '7003', 'Banán', 'Sady Dolne i Synowie', 'en:poland', 89, 1.1, 23, 0.3);
`

// index puts the products the tests add (ids from 100) into both indexes.
const index = `
INSERT INTO products_fts (rowid, name, brand)
  SELECT id, replace(name, 'ł', 'l'), coalesce(brand, '') FROM products WHERE id >= 100 AND source != 'basic';
INSERT INTO products_local_fts (rowid, name, also, brand)
  SELECT id, replace(name, 'ł', 'l'), replace(coalesce(also, ''), 'ł', 'l'), coalesce(brand, '') FROM products
  WHERE id >= 100 AND (source = 'basic' OR countries = 'en:poland');`

func TestSearchRanksEveryMatchSoldInPoland(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	build(t, path, crowd+index)
	products, _, err := open(t, path).Search(t.Context(), "Banan", 7000)
	if err != nil {
		t.Fatal(err)
	}
	got := names(products)
	// The exact name first, then the other whole word, then every prefix match;
	// what is not sold in Poland last.
	if want := []string{"Banán", "Sok banan", "Bananowy"}; len(got) != 6004 || !reflect.DeepEqual(got[:3], want) || got[6003] != "Banan" {
		t.Errorf("Search found %d products, starting %q; want 6004, starting %q and ending with Banan", len(got), got[:min(3, len(got))], want)
	}
}

func TestSearchFindsWholeWordsAmongTooManyPrefixMatchesSoldElsewhere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	build(t, path, strings.ReplaceAll(crowd, "en:poland", "en:spain")+index)
	got := search(t, open(t, path), "banan")
	if want := []string{"Banan", "Banán", "Sok banan"}; !reflect.DeepEqual(got[:3], want) {
		t.Errorf("Search starts %q, want %q", got[:3], want)
	}
}

func TestSearchPutsBasicFoodsFirstByNameOrOtherWords(t *testing.T) {
	c := open(t, fixture(t))
	for query, want := range map[string][]string{
		"march":       {"Marchew", "Sok marchew"},
		"marchew":     {"Marchew", "Sok marchew"},
		"marchewka":   {"Marchew"},
		"jaj":         {"Jajko"},
		"jaja":        {"Jajko"},
		"sok marchew": {"Sok marchew"},
	} {
		if got := search(t, c, query); !reflect.DeepEqual(got, want) {
			t.Errorf("Search(%q) = %q, want %q", query, got, want)
		}
	}
}

func TestSearchRanksByGroupThenMatchThenScans(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	build(t, path, `
INSERT INTO products (id, source, source_id, name, also, countries, scans, kcal_100g, protein_100g, carbs_100g, fat_100g) VALUES
  (100, 'off', '100', 'Ryż', NULL, 'en:germany', 999, 1, 1, 1, 1),
  (101, 'off', '101', 'Ryżowe wafle', NULL, 'en:poland', 900, 1, 1, 1, 1),
  (102, 'off', '102', 'Dobry ryż', NULL, 'en:poland', 2, 1, 1, 1, 1),
  (103, 'off', '103', 'Ryż na mleku z jabłkami', NULL, 'en:poland', 50, 1, 1, 1, 1),
  (104, 'off', '104', 'Ryż', NULL, 'en:poland', 0, 1, 1, 1, 1),
  (105, 'basic', 'wafle', 'Ryżowe wafle', '', NULL, 0, 1, 1, 1, 1),
  (106, 'basic', 'bialy', 'Ryż biały, długi i bardzo sypki', 'ryz dlugoziarnisty', NULL, 0, 1, 1, 1, 1),
  (107, 'basic', 'brazowy', 'Ryż brązowy', '', NULL, 0, 1, 1, 1, 1);`+index)
	want := []string{"Ryż biały, długi i bardzo sypki", "Ryż brązowy", "Ryżowe wafle",
		"Ryż", "Ryż na mleku z jabłkami", "Dobry ryż", "Ryżowe wafle", "Ryż"}
	if got := search(t, open(t, path), "ryz"); !reflect.DeepEqual(got, want) {
		t.Errorf("Search = %q, want %q", got, want)
	}
}

func TestSearchReturnsEveryMatchingBasicFoodDespiteTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	build(t, path, `
INSERT INTO products (id, source, source_id, name, also, countries, kcal_100g, protein_100g, carbs_100g, fat_100g) VALUES
  (100, 'basic', 'a', 'Bób', 'gotowany', NULL, 1, 1, 1, 1),
  (101, 'basic', 'b', 'Kuskus', 'gotowany', NULL, 1, 1, 1, 1),
  (102, 'off', '102', 'Gotowany groch', NULL, 'en:poland', 1, 1, 1, 1);`+index)
	products, _, err := open(t, path).Search(t.Context(), "gotowany", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(products); !reflect.DeepEqual(got, []string{"Bób", "Kuskus"}) {
		t.Errorf("Search = %q, want both basic foods and nothing more", got)
	}
}

func TestABasicFoodIsReadWithItsMeasures(t *testing.T) {
	c := open(t, fixture(t))
	got, found, err := c.Product(t.Context(), "basic:jajko")
	want := domain.CatalogProduct{
		Key: "basic:jajko", Name: "Jajko", Complete: true,
		Macros: domain.Macros{Calories: 143, Protein: 12.56, Carbs: 0.72, Fat: 9.51},
		Basic: &domain.BasicMeasures{Basis: domain.BasisGrams,
			Portions: []domain.Portion{{Name: "szt", Amount: 50}, {Name: "duża szt", Amount: 56}}},
	}
	if err != nil || !found || !reflect.DeepEqual(got, want) {
		t.Errorf("Product = %+v, %v, %v; want %+v", got, found, err, want)
	}
	if kefir, _, _ := c.Product(t.Context(), "basic:kefir"); kefir.Basis() != domain.BasisMillilitres {
		t.Errorf("Kefir's basis = %q, want ml", kefir.Basis())
	}
}

func TestACatalogFromBeforeBasicFoodsStillWorks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	build(t, path, `
DROP TABLE products_local_fts;
DELETE FROM products WHERE source = 'basic';
ALTER TABLE products DROP COLUMN scans;
ALTER TABLE products DROP COLUMN also;
ALTER TABLE products DROP COLUMN basis;
ALTER TABLE products DROP COLUMN portions;`)
	c := open(t, path)
	if got, want := search(t, c, "ser gouda"), []string{"Ser żółty Gouda", "Żółty ser Gouda"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Search = %q, want %q", got, want)
	}
	if _, found, err := c.Product(t.Context(), "off:5901234123457"); !found || err != nil {
		t.Errorf("Product found = %v, err = %v", found, err)
	}
	if _, found, err := c.ProductByBarcode(t.Context(), "5901234123457"); !found || err != nil {
		t.Errorf("ProductByBarcode found = %v, err = %v", found, err)
	}
}

func TestSearchSkipsProductsWithoutAllFourMacros(t *testing.T) {
	c := open(t, fixture(t))
	for _, name := range search(t, c, "plastry") {
		t.Errorf("found %q, which lacks fat", name)
	}
}

func TestSearchStopsAtTheLimit(t *testing.T) {
	c := open(t, fixture(t))
	products, _, err := c.Search(t.Context(), "ser", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(products); !reflect.DeepEqual(got, []string{"Ser żółty Gouda"}) {
		t.Errorf("Search = %q, want only the first", got)
	}
}

func TestAProductIsReadWhole(t *testing.T) {
	c := open(t, fixture(t))
	products, _, err := c.Search(t.Context(), "mlekovita", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.CatalogProduct{{
		Key: "off:5901234123457", Name: "Ser żółty Gouda", Brand: "Mlekovita",
		Macros: domain.Macros{Calories: 350, Protein: 26, Carbs: 1, Fat: 27}, Complete: true,
		Barcode: "05901234123457", ServingSize: "1 plaster (20 g)",
	}}
	if !reflect.DeepEqual(products, want) {
		t.Errorf("Search = %+v, want %+v", products, want)
	}

	got, found, err := c.Product(t.Context(), "off:5901234123457")
	if err != nil || !found || !reflect.DeepEqual(got, want[0]) {
		t.Errorf("Product = %+v, %v, %v; want %+v", got, found, err, want[0])
	}
	for _, key := range []string{"off:0", "nope", ""} {
		if _, found, err := c.Product(t.Context(), key); found || err != nil {
			t.Errorf("Product(%q) found = %v, err = %v; want neither", key, found, err)
		}
	}
}

func TestABarcodeIsLookedUpInAnyOfItsSpellings(t *testing.T) {
	c := open(t, fixture(t))
	for _, tt := range []struct{ code, want string }{
		{"5901234123457", "Ser żółty Gouda"},
		{"05901234123457", "Ser żółty Gouda"},
		{" 590-1234-12345-7 ", "Ser żółty Gouda"},
		{"04252614", "Oat bran"},
		{"042100005264", "Oat bran"},
		{"5900000000028", "Ser żółty plastry"},
	} {
		got, found, err := c.ProductByBarcode(t.Context(), tt.code)
		if err != nil || !found || got.Name != tt.want {
			t.Errorf("ProductByBarcode(%q) = %q, %v, %v; want %q", tt.code, got.Name, found, err, tt.want)
		}
	}
	incomplete, _, _ := c.ProductByBarcode(t.Context(), "5900000000028")
	if incomplete.Complete {
		t.Error("a product without fat reads as complete")
	}
	for _, code := range []string{"5909999999999", "123", ""} {
		if _, found, err := c.ProductByBarcode(t.Context(), code); found || err != nil {
			t.Errorf("ProductByBarcode(%q) found = %v, err = %v; want neither", code, found, err)
		}
	}
}

func TestAMissingFileMeansNoCatalog(t *testing.T) {
	c := open(t, filepath.Join(t.TempDir(), "catalog.sqlite"))
	products, installed, err := c.Search(t.Context(), "ser", 10)
	if err != nil || installed || len(products) != 0 {
		t.Errorf("Search = %v, %v, %v; want nothing, not installed, no error", products, installed, err)
	}
	if _, found, err := c.ProductByBarcode(t.Context(), "5901234123457"); found || err != nil {
		t.Errorf("ProductByBarcode found = %v, err = %v; want neither", found, err)
	}
	if _, found, err := c.Product(t.Context(), "off:5901234123457"); found || err != nil {
		t.Errorf("Product found = %v, err = %v; want neither", found, err)
	}
}

func TestAReplacedOrRemovedFileIsNoticed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "catalog.sqlite")
	c := open(t, path)
	if _, installed, _ := c.Search(t.Context(), "ser", 10); installed {
		t.Fatal("installed before the file exists")
	}

	build(t, path, "")
	if got := search(t, c, "gouda"); len(got) != 2 {
		t.Fatalf("Search after installing = %q, want both cheeses", got)
	}

	// Rebuilt under a temporary name and renamed into place, as the docs say.
	next := filepath.Join(dir, "catalog.sqlite.tmp")
	build(t, next, `UPDATE products SET name = 'Gouda renamed' WHERE id = 2;`)
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := c.Product(t.Context(), "off:5901234123457"); got.Name != "Gouda renamed" {
		t.Errorf("Product after a rebuild = %q, want the new name", got.Name)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, installed, err := c.Search(t.Context(), "ser", 10); installed || err != nil {
		t.Errorf("after removing the file installed = %v, err = %v; want neither", installed, err)
	}
}
