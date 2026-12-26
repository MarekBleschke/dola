package database_test

import (
	"slices"
	"testing"
)

// TestAddingBalanceChangesKeepsEveryRow migrates a populated database at version 4. The
// schema comparison sees neither its rows nor the CHECK constraints of the new table.
func TestAddingBalanceChangesKeepsEveryRow(t *testing.T) {
	db, before, after := migrateRows(t, 4, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from, account_id, position) VALUES
			('bank', 'Konto', 'account', '2026-01', NULL, 1), ('fwn', 'FWN', 'fund', '2026-01', 'bank', 2);
		INSERT INTO ledger_snapshot_values VALUES ('bank', '2026-01', 150000, NULL), ('fwn', '2026-01', 40000, NULL);
		INSERT INTO ledger_finished_months VALUES ('2026-01');
		INSERT INTO ledger_reviewed_balances VALUES ('fwn', '2026-01', -5);
		INSERT INTO ledger_reconciliation_notes VALUES ('fwn', '2026-01', 'Zwrot');
		INSERT INTO ledger_contribution_links VALUES ('monthly-amount', '2026-01', 'fwn');
		INSERT INTO ledger_budget_amounts VALUES ('monthly-amount', '2026-01', NULL, 500000, NULL);
		INSERT INTO plans_fwn_expenses VALUES (2026, 'car', 'recurring', 'Ubezpieczenie', 240000, 1);
		INSERT INTO platform_save_receipts VALUES ('save-1', x'01')`)
	expectRowsKept(t, before, after)

	exec(t, db, `INSERT INTO ledger_balance_changes VALUES ('repair', 'fwn', '2026-02', -150000, '', 1)`)
	for name, row := range map[string]string{
		"an unknown item": `('new', 'nope', '2026-02', 1, '', 2)`,
		"zero":            `('new', 'fwn', '2026-02', 0, '', 2)`,
		"a repeated ID":   `('repair', 'fwn', '2026-02', 1, '', 2)`,
		"no description":  `('new', 'fwn', '2026-02', 1, NULL, 2)`,
	} {
		if _, err := db.Exec(`INSERT INTO ledger_balance_changes VALUES ` + row); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := db.Exec(`DELETE FROM ledger_snapshot_items WHERE id = 'fwn'`); err == nil {
		t.Error("an item with a balance change was deleted")
	}
	if got, want := column(t, db, `SELECT concat_ws('|', id, item_id, month, amount_grosz, position) FROM ledger_balance_changes`),
		[]string{"repair|fwn|2026-02|-150000|1"}; !slices.Equal(got, want) {
		t.Errorf("balance changes = %q, want %q", got, want)
	}
}
