package database_test

import (
	"maps"
	"slices"
	"testing"
)

// TestRemovingFWDDropsItsItemsAndKeepsEveryOtherRow migrates a database with a planned and
// a bought FWD item, and made-up rows in every other table. A skarbonka and a budget entry
// named after FWD are the ledger's, so they stay too.
func TestRemovingFWDDropsItsItemsAndKeepsEveryOtherRow(t *testing.T) {
	db, before, after := migrateRows(t, 6, `
		INSERT INTO plans_fwd_plan_items VALUES
			('tv', 'Telewizor', 300000, '2026-01', '2026-12', 50000, 'Do salonu', 1, 0, NULL),
			('lamp', 'Lampa', 30000, '2025-01', '2025-03', 30000, '', 2, 1, 31000);
		INSERT INTO plans_fwn_expenses VALUES (2026, 'car', 'recurring', 'Ubezpieczenie', 240000, 1);
		INSERT INTO plans_bills VALUES ('net', 'Internet', '[]', 1200, 'fwd', 'manual', 1);
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from, retired_from, account_id, position, target_grosz, target_month, note) VALUES
			('bank', 'Konto', 'account', '2026-01', NULL, NULL, 1, NULL, NULL, ''),
			('fwd', 'FWD', 'fund', '2026-01', NULL, 'bank', 2, NULL, NULL, ''),
			('tv', 'Telewizor', 'fund', '2026-02', NULL, 'bank', 3, 300000, '2026-12', 'Do salonu');
		INSERT INTO ledger_snapshot_values VALUES ('bank', '2026-01', 150000, NULL), ('fwd', '2026-01', 50000, NULL), ('tv', '2026-02', 50000, NULL), ('bank', '2026-02', 150000, '2026-01');
		INSERT INTO ledger_confirmed_snapshot_suggestions VALUES ('bank', '2026-02');
		INSERT INTO ledger_skarbonka_holdings VALUES ('fwd', '2026-02', '["bank"]');
		INSERT INTO ledger_finished_months VALUES ('2026-01');
		INSERT INTO ledger_reviewed_balances VALUES ('fwd', '2026-01', -5);
		INSERT INTO ledger_reconciliation_notes VALUES ('fwd', '2026-01', 'Zwrot');
		INSERT INTO ledger_balance_changes VALUES ('moved', 'fwd', '2026-02', -50000, 'Telewizor', 1);
		INSERT INTO ledger_budget_entries (id, name, active_from, direction, position) VALUES ('to-fwd', 'Wpłata na FWD', '2026-01', 'expense', 2);
		INSERT INTO ledger_budget_rules VALUES ('to-fwd', '2026-01', 'fixed', 50000, NULL);
		INSERT INTO ledger_budget_retirements VALUES ('to-fwd', '2026-03');
		INSERT INTO ledger_imported_entries VALUES ('to-fwd');
		INSERT INTO ledger_contribution_links VALUES ('to-fwd', '2026-01', 'fwd');
		INSERT INTO ledger_budget_amounts VALUES ('to-fwd', '2026-01', NULL, 50000, NULL);
		INSERT INTO ledger_excel_total_months VALUES ('2026-01');
		INSERT INTO platform_save_receipts VALUES ('save-1', x'01')`)
	for table, rows := range before {
		if len(rows) == 0 {
			t.Errorf("%s has no made-up rows", table)
		}
	}
	delete(before, "plans_fwd_plan_items")
	if tables := slices.Sorted(maps.Keys(after)); !slices.Equal(tables, slices.Sorted(maps.Keys(before))) {
		t.Errorf("tables after = %q, want %q", tables, slices.Sorted(maps.Keys(before)))
	}
	expectRowsKept(t, before, after)
	if got := column(t, db, `SELECT name FROM sqlite_schema WHERE name LIKE '%fwd%'`); got != nil {
		t.Errorf("FWD left %q", got)
	}
}
