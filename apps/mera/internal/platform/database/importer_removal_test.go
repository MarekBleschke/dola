package database_test

import (
	"maps"
	"slices"
	"testing"
)

// TestRemovingTheImporterKeepsTheImportedMonths migrates a database with made-up months
// from Excel and a first live month. Only the importer's own tables go: every other row
// stays as it was.
func TestRemovingTheImporterKeepsTheImportedMonths(t *testing.T) {
	db, before, after := migrateRows(t, 3, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from, retired_from, account_id, position) VALUES
			('bank', 'Konto', 'account', '2025-01', NULL, NULL, 1), ('fwn', 'FWN', 'fund', '2025-01', NULL, 'bank', 2);
		INSERT INTO ledger_snapshot_values VALUES ('bank', '2025-02', 150000, NULL), ('fwn', '2025-02', 40000, NULL),
			('bank', '2025-03', 150000, '2025-02');
		INSERT INTO ledger_confirmed_snapshot_suggestions VALUES ('bank', '2025-03');
		INSERT INTO ledger_skarbonka_holdings VALUES ('fwn', '2025-02', '["bank"]');
		INSERT INTO ledger_finished_months VALUES ('2025-01'), ('2025-02');
		INSERT INTO ledger_reviewed_balances VALUES ('fwn', '2025-02', -5);
		INSERT INTO ledger_reconciliation_notes VALUES ('fwn', '2025-02', 'Zwrot');
		INSERT INTO ledger_budget_entries (id, name, active_from, direction, position) VALUES
			('pay', 'Pensja', '2025-01', 'income', 2), ('old-rent', 'Dawny czynsz', '2025-01', 'expense', 3),
			('rent', 'Czynsz', '2025-03', 'expense', 4);
		INSERT INTO ledger_budget_rules VALUES ('pay', '2025-01', 'variable', NULL, NULL),
			('old-rent', '2025-01', 'fixed', NULL, NULL), ('rent', '2025-03', 'fixed', 120000, 'friday');
		INSERT INTO ledger_budget_retirements VALUES ('old-rent', '2025-03');
		INSERT INTO ledger_imported_entries VALUES ('pay'), ('old-rent');
		INSERT INTO ledger_contribution_links VALUES ('old-rent', '2025-01', 'fwn');
		INSERT INTO ledger_budget_amounts VALUES ('pay', '2025-01', NULL, 500000, NULL),
			('old-rent', '2025-01', 110000, 110000, NULL), ('rent', '2025-03', NULL, NULL, 7);
		INSERT INTO ledger_excel_total_months VALUES ('2025-01');
		INSERT INTO plans_fwn_expenses VALUES (2025, 'car', 'recurring', 'Ubezpieczenie', 240000, 1);
		INSERT INTO plans_bills VALUES ('net', 'Internet', '[]', 1200, NULL, 'automatic', 1);
		INSERT INTO platform_save_receipts VALUES ('save-1', x'01');
		INSERT INTO history_cutover_sign_offs VALUES ('2025-03', 'abc', '2025-03-05T10:00:00Z', '{}');
		INSERT INTO history_imports VALUES
			('2025-01', 'total', 'net', '{"section":"snapshot","value":{"display":"1500"}}'),
			('2025-03', 'cutover-suggestion', 'rent', '{"amountGrosz":120000}')`)
	delete(before, "history_cutover_sign_offs")
	delete(before, "history_imports")
	delete(before, "plans_fwd_plan_items") // which has no made-up rows
	delete(after, "plans_fwd_plan_items")
	if tables := slices.Sorted(maps.Keys(after)); !slices.Equal(tables, slices.Sorted(maps.Keys(before))) {
		t.Errorf("tables after = %q, want %q", tables, slices.Sorted(maps.Keys(before)))
	}
	for table, rows := range before {
		if len(rows) == 0 {
			t.Errorf("%s has no made-up rows", table)
		}
	}
	expectRowsKept(t, before, after)
	if got := column(t, db, `SELECT name FROM sqlite_schema WHERE name LIKE 'history_%'`); got != nil {
		t.Errorf("the importer left %q", got)
	}
}
