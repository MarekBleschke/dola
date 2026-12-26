// Package catalog is the adapter behind meal prep's Catalog port: searches
// over the read-only SQLite file that tools/catalog builds. ziva never writes
// to it, and it is not part of ziva's database.
package catalog

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"sync"

	"modernc.org/sqlite" // also the database/sql driver

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// maxWords caps the words of a search, so a pasted paragraph can't build a
// huge query.
const maxWords = 8

// basicSource is the source of basic foods.
const basicSource = "basic"

// maxCandidates caps the matches that are ranked among products sold outside
// Poland. Ranking every match of a short word ("mi" matches over 300,000
// products) takes seconds on the full Catalog; a word or two more narrows the
// matches below the cap. Matches are taken in the file's order, so Search takes
// those of whole words first.
const maxCandidates = 5000

// names_exactly(query, name, also) says whether name, or a line of also, is
// made of exactly the words of query: domain.SearchWords with a space between.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("names_exactly", 3,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			query, _ := args[0].(string)
			name, _ := args[1].(string)
			also, _ := args[2].(string)
			for _, line := range append(strings.Split(also, "\n"), name) {
				if strings.Join(domain.SearchWords(line), " ") == query {
					return int64(1), nil
				}
			}
			return int64(0), nil
		})
}

// Catalog reads the Catalog file at a path. The file may be missing, which
// means there is no Catalog, and may be replaced while ziva runs: each call
// looks at the file again and reopens it when it changed.
type Catalog struct {
	path string

	mu   sync.Mutex
	db   *sql.DB
	file os.FileInfo
	// basics is whether the open file has basic foods; those built before
	// them lack their columns and index.
	basics bool
}

// Open returns the Catalog at path. It touches nothing until the first call.
func Open(path string) *Catalog {
	return &Catalog{path: path}
}

// Close releases the open file, if any.
func (c *Catalog) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.release()
}

func (c *Catalog) release() error {
	if c.db == nil {
		return nil
	}
	err := c.db.Close()
	c.db, c.file = nil, nil
	return err
}

// current returns the database of the file now at the path, or nil when there
// is none, and whether it has basic foods.
func (c *Catalog) current(ctx context.Context) (*sql.DB, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path == "" {
		return nil, false, nil
	}
	info, err := os.Stat(c.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, c.release()
	}
	if err != nil {
		return nil, false, fmt.Errorf("reading the Catalog: %w", err)
	}
	if c.db != nil && os.SameFile(c.file, info) && c.file.ModTime().Equal(info.ModTime()) && c.file.Size() == info.Size() {
		return c.db, c.basics, nil
	}
	if err := c.release(); err != nil {
		return nil, false, err
	}
	// immutable: the file is replaced, never changed in place, and reading it
	// must leave no journal files beside it.
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: c.path, RawQuery: "mode=ro&immutable=1"}).String())
	if err != nil {
		return nil, false, fmt.Errorf("opening the Catalog: %w", err)
	}
	var basics bool
	if err := db.QueryRowContext(ctx, `SELECT count(*) > 0 FROM sqlite_schema WHERE name = 'products_local_fts'`).Scan(&basics); err != nil {
		_ = db.Close()
		return nil, false, fmt.Errorf("opening the Catalog: %w", err)
	}
	c.db, c.file, c.basics = db, info, basics
	return db, basics, nil
}

const (
	productColumns = `SELECT p.source, p.source_id, coalesce(p.name, ''), coalesce(p.brand, ''),
		p.kcal_100g, p.protein_100g, p.carbs_100g, p.fat_100g, coalesce(p.gtin14, ''), coalesce(p.serving_size, '')`

	selectProducts = productColumns + `, coalesce(p.basis, ''), coalesce(p.portions, '[]') FROM products p`
	// selectOldProducts reads a file built before basic foods.
	selectOldProducts = productColumns + `, '', '' FROM products p`

	soldInPoland = `instr(',' || coalesce(p.countries, '') || ',', ',en:poland,') > 0`
)

func selecting(basics bool) string {
	if basics {
		return selectProducts
	}
	return selectOldProducts
}

// searchLocal ranks every match (?2) among basic foods, by any of their names,
// and products sold in Poland. Basic foods come first. In each group the best
// match does: a name that is exactly the search (?3), then every word whole
// (?1), then as a prefix. Basic foods that match equally well keep their list's
// order, and products the more scanned first. The limit (?4) never cuts off a
// basic food.
const searchLocal = `WITH
	whole AS MATERIALIZED (SELECT rowid AS id FROM products_local_fts WHERE products_local_fts MATCH ?1),
	found AS MATERIALIZED (SELECT rowid AS id, rank AS score FROM products_local_fts WHERE products_local_fts MATCH ?2)
	` + selectProducts + ` JOIN found f ON f.id = p.id
	ORDER BY p.source = '` + basicSource + `' DESC, names_exactly(?3, p.name, p.also) DESC, p.id IN (SELECT id FROM whole) DESC,
		CASE p.source WHEN '` + basicSource + `' THEN p.id END, p.scans DESC, f.score, p.id
	LIMIT max(?4, (SELECT count(*) FROM found JOIN products b ON b.id = found.id WHERE b.source = '` + basicSource + `'))`

// searchRest ranks up to maxCandidates (?3) matches among all products: those
// with every word whole (?1), then as many with every word as a prefix (?2) as
// still fit. Names that are exactly the search (?4) come first, then whole-word
// matches. The two matches' ranks are not comparable, so rank only orders
// within each. searchLocal already has the products sold in Poland, so they are
// left out; a file built before basic foods has only this search, which then
// puts them first.
func searchRest(basics bool) string {
	poland, scans, filter := soldInPoland+" DESC,", "", ""
	if basics {
		poland, scans, filter = "", "p.scans DESC,", "WHERE NOT "+soldInPoland
	}
	return `WITH
	whole AS MATERIALIZED (
		SELECT rowid AS id, rank AS score FROM products_fts WHERE products_fts MATCH ?1 LIMIT ?3),
	prefixed AS MATERIALIZED (
		SELECT rowid AS id, rank AS score FROM products_fts
		WHERE products_fts MATCH ?2 AND rowid NOT IN (SELECT id FROM whole)
		LIMIT ?3 - (SELECT count(*) FROM whole)),
	found AS (SELECT id, score, 0 AS tier FROM whole UNION ALL SELECT id, score, 1 FROM prefixed)
	` + selecting(basics) + ` JOIN found f ON f.id = p.id ` + filter + `
	ORDER BY ` + poland + ` names_exactly(?4, p.name, '') DESC, f.tier, ` + scans + ` f.score, p.id
	LIMIT ?5`
}

// Search implements app.Catalog: basic foods, then products sold in Poland,
// then the rest, which are only searched when the others leave room.
func (c *Catalog) Search(ctx context.Context, query string, limit int) ([]domain.CatalogProduct, bool, error) {
	db, basics, err := c.current(ctx)
	if err != nil || db == nil {
		return []domain.CatalogProduct{}, db != nil, err
	}
	words := domain.SearchWords(query)
	if len(words) == 0 || limit <= 0 {
		return []domain.CatalogProduct{}, true, nil
	}
	whole, prefixes, exact := ftsQuery(words, ""), ftsQuery(words, "*"), strings.Join(words, " ")
	products := []domain.CatalogProduct{}
	if basics {
		products, err = list(ctx, db, searchLocal, whole, prefixes, exact, limit)
		if err != nil {
			return nil, true, fmt.Errorf("searching the Catalog: %w", err)
		}
	}
	if len(products) < limit {
		rest, err := list(ctx, db, searchRest(basics), whole, prefixes, maxCandidates, exact, limit-len(products))
		if err != nil {
			return nil, true, fmt.Errorf("searching the Catalog: %w", err)
		}
		products = append(products, rest...)
	}
	return products, true, nil
}

func list(ctx context.Context, db *sql.DB, query string, args ...any) ([]domain.CatalogProduct, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// Product implements app.Catalog.
func (c *Catalog) Product(ctx context.Context, key string) (domain.CatalogProduct, bool, error) {
	source, id, ok := strings.Cut(key, ":")
	if !ok {
		return domain.CatalogProduct{}, false, nil
	}
	return c.one(ctx, ` WHERE p.source = ? AND p.source_id = ?`, source, id)
}

// ProductByBarcode implements app.Catalog. Open Food Facts wins over USDA,
// then a complete product, then the newest.
func (c *Catalog) ProductByBarcode(ctx context.Context, code string) (domain.CatalogProduct, bool, error) {
	gtin, err := domain.NormalizeGTIN(code)
	if err != nil {
		return domain.CatalogProduct{}, false, nil
	}
	return c.one(ctx, `
		WHERE p.gtin14 = ? AND p.source IN ('off', 'usda')
		ORDER BY p.source = 'off' DESC,
			p.kcal_100g IS NOT NULL AND p.protein_100g IS NOT NULL AND p.carbs_100g IS NOT NULL AND p.fat_100g IS NOT NULL DESC,
			p.updated_at DESC, p.id
		LIMIT 1`, gtin.GTIN14)
}

// one returns the first product that where, the rest of a query, finds.
func (c *Catalog) one(ctx context.Context, where string, args ...any) (domain.CatalogProduct, bool, error) {
	db, basics, err := c.current(ctx)
	if err != nil || db == nil {
		return domain.CatalogProduct{}, false, err
	}
	products, err := list(ctx, db, selecting(basics)+where, args...)
	if err != nil {
		return domain.CatalogProduct{}, false, fmt.Errorf("reading the Catalog: %w", err)
	}
	if len(products) == 0 {
		return domain.CatalogProduct{}, false, nil
	}
	return products[0], true, nil
}

func scan(rows *sql.Rows) ([]domain.CatalogProduct, error) {
	defer rows.Close()
	products := []domain.CatalogProduct{}
	for rows.Next() {
		var p domain.CatalogProduct
		var source, id, basis, portions string
		var calories, protein, carbs, fat sql.NullFloat64
		if err := rows.Scan(&source, &id, &p.Name, &p.Brand, &calories, &protein, &carbs, &fat, &p.Barcode, &p.ServingSize, &basis, &portions); err != nil {
			return nil, err
		}
		p.Key = source + ":" + id
		p.Macros = domain.Macros{Calories: calories.Float64, Protein: protein.Float64, Carbs: carbs.Float64, Fat: fat.Float64}
		p.Complete = calories.Valid && protein.Valid && carbs.Valid && fat.Valid
		if source == basicSource {
			p.Basic = &domain.BasicMeasures{Basis: domain.Basis(basis)}
			if err := json.Unmarshal([]byte(portions), &p.Basic.Portions); err != nil {
				return nil, fmt.Errorf("portions of %s: %w", p.Key, err)
			}
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

// ftsQuery turns words into an FTS5 query that needs every one of them, each
// followed by suffix: "*" makes them prefixes, so "plat", "ows" becomes
// "plat"* "ows"*. The words are domain.SearchWords, the ones food search
// compares: the index folds case and most diacritics itself, but not ł, which
// tools/catalog/search_index.py folds to l as SearchWords does.
func ftsQuery(words []string, suffix string) string {
	if len(words) > maxWords {
		words = words[:maxWords]
	}
	terms := make([]string, 0, len(words))
	for _, word := range words {
		terms = append(terms, `"`+word+`"`+suffix)
	}
	return strings.Join(terms, " ")
}
