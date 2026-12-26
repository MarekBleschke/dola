package database_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

// open opens the database at path, which must succeed, and closes it at the end
// of the test.
func open(t *testing.T, path string) (db *sql.DB, created bool) {
	t.Helper()
	db, created, err := database.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db, created
}

func exec(t *testing.T, db *sql.DB, statement string) {
	t.Helper()
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
}

func column(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatal(err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return values
}

func TestAFreshDatabaseStartsWithTheFourMealTypes(t *testing.T) {
	db, created := open(t, filepath.Join(t.TempDir(), "ziva.db"))

	if !created {
		t.Error("created = false, want true for a fresh database")
	}
	got := column(t, db, `SELECT name FROM mealprep_meal_types ORDER BY position`)
	if want := []string{"Breakfast", "Lunch", "Dinner", "Snack"}; !slices.Equal(got, want) {
		t.Errorf("meal types = %q, want %q", got, want)
	}
}

func TestALaterStartKeepsTheData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ziva.db")
	first, _ := open(t, path)
	if _, err := first.Exec(`DELETE FROM mealprep_meal_types WHERE name = 'Snack'`); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, created := open(t, path)

	if created {
		t.Error("created = true, want false for an existing database")
	}
	got := column(t, second, `SELECT name FROM mealprep_meal_types ORDER BY position`)
	if want := []string{"Breakfast", "Lunch", "Dinner"}; !slices.Equal(got, want) {
		t.Errorf("meal types = %q, want %q", got, want)
	}
}
