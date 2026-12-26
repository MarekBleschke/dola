package database_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/ziva/migrations"
)

func rawSQLite(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// TestVariantGroupsArriveWithEveryRecipeUngrouped migrates a database on the
// baseline's schema, holding a recipe, with the embedded migrations.
func TestVariantGroupsArriveWithEveryRecipeUngrouped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ziva.db")
	db := rawSQLite(t, path)
	baseline, err := migrations.Scripts.ReadFile("0000-baseline.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(t, db, string(baseline))
	exec(t, db, `INSERT INTO platform_schema (id, version) VALUES (1, 0)`)
	exec(t, db, `INSERT INTO mealprep_recipes (id, name, servings, override_calories, override_protein, override_carbs, override_fat) VALUES (1, 'Dal', 2, 300, 15, 40, 8)`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := database.Migrate(path); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	db = rawSQLite(t, path)
	if got := column(t, db, `SELECT name || ':' || coalesce(variant_group_id, 'none') FROM mealprep_recipes`); !slices.Equal(got, []string{"Dal:none"}) {
		t.Errorf("recipes = %q, want Dal with no group", got)
	}
	if got := column(t, db, `SELECT count(*) FROM mealprep_variant_groups`); !slices.Equal(got, []string{"0"}) {
		t.Errorf("variant groups = %q, want none", got)
	}
	exec(t, db, `INSERT INTO mealprep_variant_groups (name) VALUES ('Owsianka')`)
	exec(t, db, `UPDATE mealprep_recipes SET variant_group_id = 1`)
}
