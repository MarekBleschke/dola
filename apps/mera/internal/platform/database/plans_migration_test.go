package database_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/mera/migrations"
)

func exec(t *testing.T, db *sql.DB, statement string) {
	t.Helper()
	if _, err := db.Exec(statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// column returns the first column of a query's rows as text.
func column(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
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

// TestThePlansAndSaveReceiptsKeepTheirRowsUnderTheirNewNames migrates a database on
// the baseline's schema with the embedded migrations.
func TestThePlansAndSaveReceiptsKeepTheirRowsUnderTheirNewNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := migrations.Scripts.ReadFile("0000-baseline.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(t, db, string(baseline))
	exec(t, db, `INSERT INTO platform_schema (id, version) VALUES (1, 0)`)
	exec(t, db, `INSERT INTO fwn_expenses VALUES (2026, 'tyres', 'recurring', 'Opony', 80000, 2), (2026, 'trip', 'one-off', 'Wyjazd', 5000, 1)`)
	exec(t, db, `INSERT INTO bills VALUES ('water', 'Woda', '[{"month":3,"amountGrosz":100}]', NULL, 'lipabank', 'manual', 4)`)
	exec(t, db, `INSERT INTO save_receipts VALUES ('a-save', x'0102')`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := database.Migrate(path); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	db, _, err = database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for query, want := range map[string][]string{
		`SELECT concat_ws('|', year, id, kind, name, amount_grosz, position) FROM plans_fwn_expenses ORDER BY position`: {
			"2026|trip|one-off|Wyjazd|5000|1", "2026|tyres|recurring|Opony|80000|2"},
		`SELECT concat_ws('|', id, name, charges, linked_item_id, payment_method, position)
			FROM plans_bills`: {`water|Woda|[{"month":3,"amountGrosz":100}]|lipabank|manual|4`},
		`SELECT id || '|' || hex(fingerprint) FROM platform_save_receipts`:                                          {"a-save|0102"},
		`SELECT name FROM sqlite_schema WHERE name IN ('fwn_expenses', 'fwd_plan_items', 'bills', 'save_receipts')`: nil,
	} {
		if got := column(t, db, query); !slices.Equal(got, want) {
			t.Errorf("%s\n= %q, want %q", query, got, want)
		}
	}
}
