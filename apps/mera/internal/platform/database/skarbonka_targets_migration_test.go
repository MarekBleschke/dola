package database_test

import (
	"slices"
	"testing"
)

// TestAddingSkarbonkaTargetsKeepsEveryRow migrates a populated database at version 5. The
// schema comparison sees neither its rows nor the CHECK constraint of the target amount.
func TestAddingSkarbonkaTargetsKeepsEveryRow(t *testing.T) {
	db, before, after := migrateRows(t, 5, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from, retired_from, account_id, position) VALUES
			('bank', 'Konto', 'account', '2026-01', NULL, NULL, 1), ('fwn', 'FWN', 'fund', '2026-01', NULL, 'bank', 2),
			('old', 'Dawna', 'fund', '2026-01', '2026-02', NULL, 3);
		INSERT INTO ledger_snapshot_values VALUES ('bank', '2026-01', 150000, NULL), ('fwn', '2026-01', 40000, NULL), ('bank', '2026-02', 150000, '2026-01');
		INSERT INTO ledger_confirmed_snapshot_suggestions VALUES ('bank', '2026-02');
		INSERT INTO ledger_skarbonka_holdings VALUES ('fwn', '2026-02', '["bank"]');
		INSERT INTO ledger_finished_months VALUES ('2026-01'), ('2026-02');
		INSERT INTO ledger_reviewed_balances VALUES ('fwn', '2026-01', -5);
		INSERT INTO ledger_reconciliation_notes VALUES ('fwn', '2026-01', 'Zwrot');
		INSERT INTO ledger_balance_changes VALUES ('repair', 'fwn', '2026-02', -1500, 'Auto', 1)`)
	expectRowsKept(t, before, after)
	const targets = `SELECT concat_ws('|', id, coalesce(target_grosz, 'none'), coalesce(target_month, 'none'), '"' || note || '"') FROM ledger_snapshot_items ORDER BY position`
	if got, want := column(t, db, targets), []string{`bank|none|none|""`, `fwn|none|none|""`, `old|none|none|""`}; !slices.Equal(got, want) {
		t.Errorf("targets = %q, want none: %q", got, want)
	}
	for name, change := range map[string]string{"a target of zero": `target_grosz = 0`, "a missing note": `note = NULL`} {
		if _, err := db.Exec(`UPDATE ledger_snapshot_items SET ` + change + ` WHERE id = 'fwn'`); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
