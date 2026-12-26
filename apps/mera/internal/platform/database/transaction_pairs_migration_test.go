package database_test

import (
	"slices"
	"testing"
)

func TestTransactionsStayOnTheirOwnUntilTwoArePaired(t *testing.T) {
	db, before, after := migrateRows(t, 9, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('bank', 'Konto', 'account', '2026-01'), ('cash', 'Gotówka', 'cash', '2026-01');
		INSERT INTO ledger_transactions VALUES ('first', 'bank', '2026-01-01', 1000, '', 1, 1), ('fee', 'bank', '2026-02-01', -5, 'Opłata', 0, 2)`)
	expectRowsKept(t, before, after)
	const pairs = `SELECT id || '|' || coalesce(pair_id, 'none') FROM ledger_transactions ORDER BY id`
	if got, want := column(t, db, pairs), []string{"fee|none", "first|none"}; !slices.Equal(got, want) {
		t.Errorf("pairs = %q, want %q", got, want)
	}

	exec(t, db, `INSERT INTO ledger_transactions VALUES ('out', 'bank', '2026-02-02', -7, '', 0, 3, 'in'), ('in', 'cash', '2026-02-02', 7, '', 0, 4, 'out')`)
	for name, change := range map[string]string{
		"one without the other": `INSERT INTO ledger_transactions VALUES ('alone', 'bank', '2026-02-02', 1, '', 0, 5, 'nope')`,
		"a third one":           `INSERT INTO ledger_transactions VALUES ('third', 'bank', '2026-02-02', 1, '', 0, 5, 'in')`,
		"deleting only one":     `DELETE FROM ledger_transactions WHERE id = 'in'`,
	} {
		if _, err := db.Exec(change); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	exec(t, db, `DELETE FROM ledger_transactions WHERE id IN ('in', 'out')`)
}
