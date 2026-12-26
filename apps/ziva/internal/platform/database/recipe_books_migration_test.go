package database_test

import (
	"database/sql"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/ziva/migrations"
)

// migrateLibrary makes a database on the schema of an earlier version, holding
// the variant High-protein lasagna (3) in the group Lasagna (7) and what
// statements add. It returns the database migrated with the embedded
// migrations.
func migrateLibrary(t *testing.T, version int, statements ...string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ziva.db")
	db := rawSQLite(t, path)
	// In the order of their numbers, which start at 0.
	scripts, err := fs.Glob(migrations.Scripts, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range scripts[:version+1] {
		script, err := migrations.Scripts.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, db, string(script))
	}
	exec(t, db, fmt.Sprintf(`INSERT INTO platform_schema (id, version) VALUES (1, %d)`, version))
	exec(t, db, `INSERT INTO mealprep_variant_groups (id, name) VALUES (7, 'Lasagna')`)
	exec(t, db, `INSERT INTO mealprep_recipes (id, revision, name, servings, variant_group_id) VALUES (3, 5, 'High-protein lasagna', 4, 7)`)
	for _, statement := range statements {
		exec(t, db, statement)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Migrate(path); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return rawSQLite(t, path)
}

// TestRecipeBooksArriveEmptyAndLeaveTheLibraryAlone migrates a database on the
// schema before recipe books, holding a variant, its group and a tag, with the
// embedded migrations.
func TestRecipeBooksArriveEmptyAndLeaveTheLibraryAlone(t *testing.T) {
	db := migrateLibrary(t, 1,
		`INSERT INTO mealprep_recipe_tags (recipe_id, tag) VALUES (3, 'dinner')`,
	)

	library := column(t, db, `
		SELECT concat_ws(':', r.id, r.revision, r.name, r.servings, g.id, g.name, t.tag)
		FROM mealprep_recipes r
		JOIN mealprep_variant_groups g ON g.id = r.variant_group_id
		JOIN mealprep_recipe_tags t ON t.recipe_id = r.id`)
	if want := []string{"3:5:High-protein lasagna:4.0:7:Lasagna:dinner"}; !slices.Equal(library, want) {
		t.Errorf("library = %q, want %q", library, want)
	}
	if got := column(t, db, `SELECT count(*) FROM mealprep_recipe_books`); !slices.Equal(got, []string{"0"}) {
		t.Errorf("recipe books = %q, want none", got)
	}
	exec(t, db, `INSERT INTO mealprep_recipe_books (name) VALUES ('Weeknight dinners')`)
}

// TestFiledRecipesArriveEmptyAndLeaveBooksAlone migrates a database on the
// schema before recipes could be filed, holding a book and a variant.
func TestFiledRecipesArriveEmptyAndLeaveBooksAlone(t *testing.T) {
	db := migrateLibrary(t, 2,
		`INSERT INTO mealprep_recipe_books (id, name) VALUES (9, 'Weeknight dinners')`,
	)

	kept := column(t, db, `
		SELECT concat_ws(':', r.id, r.revision, r.name, r.servings, r.variant_group_id, b.id, b.name)
		FROM mealprep_recipes r, mealprep_recipe_books b`)
	if want := []string{"3:5:High-protein lasagna:4.0:7:9:Weeknight dinners"}; !slices.Equal(kept, want) {
		t.Errorf("recipes and books = %q, want %q", kept, want)
	}
	if got := column(t, db, `SELECT count(*) FROM mealprep_recipe_book_recipes`); !slices.Equal(got, []string{"0"}) {
		t.Errorf("filed recipes = %q, want none", got)
	}
	exec(t, db, `INSERT INTO mealprep_recipe_book_recipes (book_id, recipe_id) VALUES (9, 3)`)
}

// TestFiledVariantGroupsArriveEmptyAndLeaveFiledRecipesAlone migrates a
// database on the schema before groups could be filed, holding a book with a
// variant filed in it.
func TestFiledVariantGroupsArriveEmptyAndLeaveFiledRecipesAlone(t *testing.T) {
	db := migrateLibrary(t, 3,
		`INSERT INTO mealprep_recipe_books (id, name) VALUES (9, 'Weeknight dinners')`,
		`INSERT INTO mealprep_recipe_book_recipes (book_id, recipe_id) VALUES (9, 3)`,
	)

	kept := column(t, db, `
		SELECT concat_ws(':', r.id, r.revision, r.name, r.servings, g.id, g.name, b.id, b.name)
		FROM mealprep_recipe_book_recipes f
		JOIN mealprep_recipe_books b ON b.id = f.book_id
		JOIN mealprep_recipes r ON r.id = f.recipe_id
		JOIN mealprep_variant_groups g ON g.id = r.variant_group_id`)
	if want := []string{"3:5:High-protein lasagna:4.0:7:Lasagna:9:Weeknight dinners"}; !slices.Equal(kept, want) {
		t.Errorf("filed recipes = %q, want %q", kept, want)
	}
	if got := column(t, db, `SELECT count(*) FROM mealprep_recipe_book_variant_groups`); !slices.Equal(got, []string{"0"}) {
		t.Errorf("filed variant groups = %q, want none", got)
	}
	exec(t, db, `INSERT INTO mealprep_recipe_book_variant_groups (book_id, variant_group_id) VALUES (9, 7)`)
}
