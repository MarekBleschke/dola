package database_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// highestMigration reads the number of the last script in migrations/, the
// version a fresh database must carry.
func highestMigration(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("..", "..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	numbered := regexp.MustCompile(`^(\d{4})-.*\.sql$`)
	highest := -1
	for _, entry := range entries {
		if match := numbered.FindStringSubmatch(entry.Name()); match != nil {
			n, err := strconv.Atoi(match[1])
			if err != nil {
				t.Fatal(err)
			}
			highest = max(highest, n)
		}
	}
	if highest < 0 {
		t.Fatal("no migrations in migrations/")
	}
	return highest
}

func TestAFreshDatabaseCarriesTheHighestMigrationNumber(t *testing.T) {
	db, _ := open(t, filepath.Join(t.TempDir(), "ziva.db"))

	want := []string{strconv.Itoa(highestMigration(t))}
	if got := column(t, db, `SELECT version FROM platform_schema`); !slices.Equal(got, want) {
		t.Errorf("stored version = %q, want %q", got, want)
	}
}

func TestEveryTableCarriesItsModulePrefix(t *testing.T) {
	db, _ := open(t, filepath.Join(t.TempDir(), "ziva.db"))

	tables := column(t, db, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)

	if !slices.Contains(tables, "platform_schema") || !slices.Contains(tables, "mealprep_grocery_lists") {
		t.Errorf("tables = %q, want platform_schema and mealprep_grocery_lists among them", tables)
	}
	for _, table := range tables {
		if !strings.HasPrefix(table, "mealprep_") && !strings.HasPrefix(table, "intake_") && !strings.HasPrefix(table, "platform_") {
			t.Errorf("table %s has no module prefix", table)
		}
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	db, _ := open(t, filepath.Join(t.TempDir(), "ziva.db"))

	_, err := db.Exec(`INSERT INTO mealprep_ingredients (recipe_id, position, amount, name) VALUES (404, 0, 1, 'milk')`)

	if err == nil {
		t.Error("an ingredient of a missing recipe was stored")
	}
}

func TestAMacroOverrideIsAllFourValuesOrNone(t *testing.T) {
	db, _ := open(t, filepath.Join(t.TempDir(), "ziva.db"))
	exec(t, db, `INSERT INTO mealprep_recipes (id, name, servings) VALUES (1, 'Unknown', 1)`)
	exec(t, db, `INSERT INTO mealprep_recipes (id, name, servings, override_calories, override_protein, override_carbs, override_fat) VALUES (2, 'Known', 1, 0, 0, 0, 0)`)

	_, err := db.Exec(`INSERT INTO mealprep_recipes (id, name, servings, override_calories) VALUES (3, 'Half', 1, 300)`)

	if err == nil {
		t.Error("a recipe with only some override values was stored")
	}
}

func TestDeletingARecipeInUseNeedsItsMealsToBecomePlaceholders(t *testing.T) {
	db, _ := open(t, filepath.Join(t.TempDir(), "ziva.db"))
	exec(t, db, `INSERT INTO mealprep_recipes (id, name, servings, override_calories, override_protein, override_carbs, override_fat) VALUES (1, 'Dal', 2, 300, 15, 40, 8)`)
	exec(t, db, `INSERT INTO mealprep_plans (id, name) VALUES (1, 'Week')`)
	exec(t, db, `INSERT INTO mealprep_plan_days (id, plan_id, position, label) VALUES (1, 1, 0, 'Monday')`)
	exec(t, db, `INSERT INTO mealprep_plan_meals (id, day_id, position, meal_type_id, recipe_id, servings) VALUES (1, 1, 0, 1, 1, 2)`)

	if _, err := db.Exec(`DELETE FROM mealprep_recipes WHERE id = 1`); err == nil {
		t.Fatal("a recipe in use was deleted while its meals still pointed at it")
	}

	exec(t, db, `UPDATE mealprep_plan_meals SET recipe_id = NULL, placeholder_name = 'Dal' WHERE id = 1`)
	exec(t, db, `DELETE FROM mealprep_recipes WHERE id = 1`)
}

// TestNoPlanCanBeMarkedAsCurrent holds that a plan is always named explicitly:
// the schema has nowhere to store a default one.
func TestNoPlanCanBeMarkedAsCurrent(t *testing.T) {
	db, _ := open(t, filepath.Join(t.TempDir(), "ziva.db"))

	columns := column(t, db, `SELECT name FROM pragma_table_info('mealprep_plans')`)
	if want := []string{"id", "revision", "name", "updated_at"}; !slices.Equal(columns, want) {
		t.Errorf("columns of a plan = %q, want %q", columns, want)
	}
	indexes := column(t, db, `SELECT name FROM pragma_index_list('mealprep_plans')`)
	if len(indexes) != 0 {
		t.Errorf("indexes on plans = %q, want none", indexes)
	}
}
