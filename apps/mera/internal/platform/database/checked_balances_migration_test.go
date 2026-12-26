package database_test

import "testing"

// TestAddingCheckedBalancesKeepsEveryRow migrates a populated database at the version before.
// No balance was checked until then, in open months either.
func TestAddingCheckedBalancesKeepsEveryRow(t *testing.T) {
	db, before, after := migrateRows(t, 8, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('bank', 'Konto', 'account', '2026-01'), ('fwn', 'FWN', 'fund', '2026-01');
		INSERT INTO ledger_transactions (id, item_id, day, amount_grosz, description, is_opening, position) VALUES
			('first', 'bank', '2026-01-01', 1000, '', 1, 1), ('salary', 'bank', '2026-02-10', 500, 'Premia', 0, 2);
		INSERT INTO ledger_former_notes VALUES ('fwn', '2026-01', 'Zwrot');
		INSERT INTO ledger_finished_months VALUES ('2026-01')`)
	expectRowsKept(t, before, after)
	if got := column(t, db, `SELECT item_id FROM ledger_checked_balances`); len(got) != 0 {
		t.Errorf("checked balances = %q, want none", got)
	}
	exec(t, db, `INSERT INTO ledger_checked_balances (item_id, month, amount_grosz) VALUES ('bank', '2026-02', 1500), ('bank', '2026-03', -1)`)
	for name, values := range map[string]string{
		"a second one for the month": `('bank', '2026-02', 7)`, "one of no item": `('missing', '2026-02', 7)`, "one without an amount": `('fwn', '2026-02', NULL)`,
	} {
		if _, err := db.Exec(`INSERT INTO ledger_checked_balances (item_id, month, amount_grosz) VALUES ` + values); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
