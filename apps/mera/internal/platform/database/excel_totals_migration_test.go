package database_test

import (
	"slices"
	"testing"
)

func TestMonthsWithOnlyExcelTotalsKnowWhatTheConversionLeftInThem(t *testing.T) {
	db, before, after := migrateRows(t, 10, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('fwn', 'FWN', 'fund', '2025-01');
		INSERT INTO ledger_transactions (id, item_id, day, amount_grosz, description, is_opening, position) VALUES
			('first', 'fwn', '2025-01-01', 1000, '', 1, 1), ('second', 'fwn', '2025-01-31', 5, '', 0, 2), ('later', 'fwn', '2025-03-31', 5, '', 0, 3);
		INSERT INTO ledger_excel_total_months VALUES ('2025-01'), ('2025-02')`)
	expectRowsKept(t, before, after)
	got := column(t, db, `SELECT month || transaction_ids FROM ledger_excel_total_months ORDER BY month`)
	if want := []string{`2025-01["first","second"]`, `2025-02[]`}; !slices.Equal(got, want) {
		t.Errorf("transactions = %q, want %q", got, want)
	}
}
