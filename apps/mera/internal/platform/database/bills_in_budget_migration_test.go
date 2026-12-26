package database_test

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

const billsBefore = `
	INSERT INTO plans_bills VALUES ('net', 'Internet', '[{"month":1,"amountGrosz":100}]', NULL, 'bank', 'manual', 7);
	INSERT INTO ledger_budget_entries (id, name, active_from, position) VALUES ('rent', 'Czynsz', '2026-01', 5);`

func TestTheBillsEntryStartsAfterTheFinishedMonths(t *testing.T) {
	for name, tt := range map[string]struct{ finished, from string }{
		"none finished":     {"", "2026-12"},
		"an earlier one":    {`INSERT INTO ledger_finished_months VALUES ('2026-10'), ('2026-11')`, "2026-12"},
		"December finished": {`INSERT INTO ledger_finished_months VALUES ('2026-11'), ('2026-12')`, "2027-01"},
	} {
		t.Run(name, func(t *testing.T) {
			db, before, after := migrateRows(t, 12, billsBefore+tt.finished)
			for query, want := range map[string][]string{
				`SELECT concat_ws('|', id, name, charges, linked_item_id, payment_method, position) FROM plans_bills`:                                        {`net|Internet|[{"month":1,"amountGrosz":100}]|bank|manual|7`},
				`SELECT concat_ws('|', name, active_from, direction, position) FROM ledger_budget_entries WHERE id = 'monthly-bills'`:                        {"Opłaty miesięczne|" + tt.from + "|expense|6"},
				`SELECT concat_ws('|', effective_from, kind, coalesce(default_amount_grosz, '-')) FROM ledger_budget_rules WHERE entry_id = 'monthly-bills'`: {tt.from + "|fixed|-"},
			} {
				if got := column(t, db, query); !slices.Equal(got, want) {
					t.Errorf("%s\n= %q, want %q", query, got, want)
				}
			}
			for _, table := range []string{"plans_bills", "ledger_budget_entries", "ledger_budget_rules"} {
				delete(before, table)
			}
			expectRowsKept(t, before, after)
		})
	}
}

func TestABillWithOnlyAnAnnualCostStopsTheMigration(t *testing.T) {
	path, db := databaseAt(t, 12, billsBefore+`
		INSERT INTO plans_bills VALUES ('oc', 'Ubezpieczenie OC', '[]', 1200, NULL, 'manual', 8), ('tv', 'Abonament', '[]', 0, NULL, 'manual', 9);`)
	_, err := database.Migrate(path)
	if err == nil || !strings.Contains(err.Error(), "Ubezpieczenie OC, Abonament") || strings.Contains(err.Error(), "Internet") {
		t.Fatalf("Migrate: %v, want a refusal that names the two", err)
	}
	requireVersion12(t, db)
}

func requireVersion12(t *testing.T, db *sql.DB) {
	t.Helper()
	if got := column(t, db, `SELECT version || '|' || (SELECT count(*) FROM plans_bills WHERE annual_cost_grosz IS NOT NULL) FROM platform_schema`); !slices.Equal(got, []string{"12|2"}) {
		t.Errorf("version and annual opłaty = %q", got)
	}
}
