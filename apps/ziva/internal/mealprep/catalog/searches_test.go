package catalog_test

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
)

// basicSearches are everyday searches, many half typed, and the basic food of
// tools/catalog/basic_foods.json each must list first.
var basicSearches = []struct{ query, first string }{
	{"bana", "banan"},
	{"banan", "banan"},
	{"jabł", "jablko"},
	{"jabłko", "jablko"},
	{"jabłka", "jablko"},
	{"pomid", "pomidor"},
	{"ogór", "ogorek"},
	{"march", "marchew"},
	{"marchew", "marchew"},
	{"marchewka", "marchew"},
	{"cebula", "cebula"},
	{"papryka", "papryka-czerwona"},
	{"ziemniaki", "ziemniaki"},
	{"mlek", "mleko-2"},
	{"mleko", "mleko-2"},
	{"jajk", "jajko"},
	{"jajko", "jajko"},
	{"jaja", "jajko"},
	{"ser", "ser-zolty"},
	{"ser żółty", "ser-zolty"},
	{"ser biały", "twarog-poltlusty"},
	{"twaróg", "twarog-poltlusty"},
	{"jogurt", "jogurt-naturalny"},
	{"masło", "maslo"},
	{"kurczak", "piers-z-kurczaka"},
	{"szynka", "szynka"},
	{"ryż", "ryz-bialy"},
	{"makaron", "makaron"},
	{"kasza", "kasza-gryczana"},
	{"płatki", "platki-owsiane"},
	{"owsianka", "owsianka"},
	{"chleb", "chleb"},
	{"bułka", "bulka"},
	{"cukier", "cukier"},
	{"pączek", "paczek"},
	{"sernik", "sernik"},
}

// checkBasicSearches runs every search and reports how long the slowest took.
func checkBasicSearches(t *testing.T, c *catalog.Catalog, limit time.Duration) {
	t.Helper()
	for _, s := range basicSearches {
		start := time.Now()
		products, _, err := c.Search(t.Context(), s.query, 20)
		took := time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		if len(products) == 0 || products[0].Key != "basic:"+s.first {
			t.Errorf("%q lists %q first, want %s", s.query, names(products), s.first)
			continue
		}
		t.Logf("%-10s %4d ms  %s", s.query, took.Milliseconds(), strings.Join(names(products[:min(4, len(products))]), " | "))
		if limit > 0 && took > limit {
			t.Errorf("%q took %v, more than %v", s.query, took, limit)
		}
	}
}

// The real list, among competing products, without the full Catalog.
func TestBasicFoodSearches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	build(t, path, `DELETE FROM products WHERE source = 'basic';
INSERT INTO products_local_fts (products_local_fts) VALUES ('delete-all');`)
	addListedFoods(t, path)
	checkBasicSearches(t, open(t, path), 0)
}

// addListedFoods puts the names of tools/catalog/basic_foods.json in the
// Catalog at path, and after each a product sold in Poland with that very name.
func addListedFoods(t *testing.T, path string) {
	t.Helper()
	file, err := os.ReadFile("../../../tools/catalog/basic_foods.json")
	if err != nil {
		t.Fatal(err)
	}
	var foods []struct {
		ID   string   `json:"id"`
		Name string   `json:"name"`
		Also []string `json:"also"`
	}
	if err := json.Unmarshal(file, &foods); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := 100
	add := func(source, sourceID, name, also, countries string, scans int) {
		if _, err := db.Exec(`INSERT INTO products (id, source, source_id, name, also, countries, scans,
			kcal_100g, protein_100g, carbs_100g, fat_100g)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1, 1, 1, 1)`, id, source, sourceID, name, also, countries, scans); err != nil {
			t.Fatal(err)
		}
		id++
	}
	for _, f := range foods {
		add("basic", f.ID, f.Name, strings.Join(f.Also, "\n"), "", 0)
		add("off", "rival-"+f.ID, f.Name, "", "en:poland", 1000)
	}
	if _, err := db.Exec(index); err != nil {
		t.Fatal(err)
	}
}

// The same searches on a full Catalog, with their time: mise run catalog:check.
func TestBasicFoodSearchesOnTheFullCatalog(t *testing.T) {
	path := os.Getenv("ZIVA_CHECK_CATALOG")
	if path == "" {
		t.Skip("ZIVA_CHECK_CATALOG names no Catalog to check")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	checkBasicSearches(t, open(t, path), 200*time.Millisecond)
}
