package database_test

import (
	"slices"
	"testing"
)

// TestTheLedgerKeepsItsRowsViewAndTriggersUnderItsName migrates a populated database from
// before the ledger's tables had its prefix. The schema comparison sees neither rows nor
// what a view selects.
func TestTheLedgerKeepsItsRowsViewAndTriggersUnderItsName(t *testing.T) {
	db, _, _ := migrateRows(t, 1, `
		INSERT INTO snapshot_items (id, name, kind, active_from, retired_from, account_id, position) VALUES
			('bank', 'Konto', 'account', '2026-01', NULL, NULL, 1), ('save', 'Lokata', 'deposit', '2026-01', NULL, NULL, 2),
			('fwn', 'FWN', 'fund', '2026-01', NULL, 'bank', 3), ('trip', 'Wakacje', 'fund', '2026-01', '2026-05', NULL, 4);
		INSERT INTO snapshot_values VALUES ('bank', '2026-01', 500, NULL), ('bank', '2026-02', 500, '2026-01');
		INSERT INTO confirmed_snapshot_suggestions VALUES ('bank', '2026-02');
		INSERT INTO skarbonka_holdings VALUES ('fwn', '2026-03', '["bank","save"]');
		INSERT INTO finished_months VALUES ('2026-01');
		INSERT INTO reviewed_balances VALUES ('fwn', '2026-01', -5);
		INSERT INTO reconciliation_notes VALUES ('fwn', '2026-01', 'Zwrot');
		INSERT INTO budget_entries (id, name, active_from, direction, position) VALUES
			('live', 'Wpłata', '2026-01', 'expense', 2), ('old', 'Dawna wpłata', '2025-12', 'expense', 3);
		INSERT INTO budget_rules VALUES ('live', '2026-01', 'fixed', 100, 'friday'), ('old', '2025-12', 'variable', NULL, NULL);
		INSERT INTO budget_retirements VALUES ('live', '2027-01');
		INSERT INTO history_budget_entries VALUES ('old');
		INSERT INTO contribution_links VALUES ('live', '2026-01', 'fwn'), ('old', '2025-12', 'trip');
		INSERT INTO budget_amounts VALUES ('live', '2026-01', 7, 8, 9);
		INSERT INTO cutover_sign_offs VALUES ('2026-01', 'abc', '2026-01-05T10:00:00Z', '{}');
		INSERT INTO history_imports VALUES
			('2025-10', 'total', 'net', '{"section":"snapshot","value":{"display":"1500"}}'),
			('2025-10', 'total', 'cash', '{"section":"snapshot","value":{"display":"0"}}'),
			('2025-11', 'total', 'net', '{"section":"snapshot","value":{"display":null}}'),
			('2025-12', 'total', 'income', '{"section":"budget","value":{"display":"10"}}'),
			('2026-03', 'cutover-suggestion', 'live', '{"section":"snapshot","value":{"display":"1"}}')`)
	requireColumns := func(tests map[string][]string) {
		t.Helper()
		for query, want := range tests {
			if got := column(t, db, query); !slices.Equal(got, want) {
				t.Errorf("%s\n= %q, want %q", query, got, want)
			}
		}
	}
	const recorded = `SELECT concat_ws('|', entry_id, month, coalesce(destination_id, 'none')) FROM ledger_recorded_destinations ORDER BY entry_id, month`
	requireColumns(map[string][]string{
		`SELECT concat_ws('|', id, name, kind, active_from, coalesce(retired_from, '-'), coalesce(account_id, '-'), position)
			FROM ledger_snapshot_items ORDER BY position`: {"bank|Konto|account|2026-01|-|-|1", "save|Lokata|deposit|2026-01|-|-|2",
			"fwn|FWN|fund|2026-01|-|bank|3", "trip|Wakacje|fund|2026-01|2026-05|-|4"},
		`SELECT concat_ws('|', item_id, month, amount_grosz, coalesce(reused_from_month, '-')) FROM ledger_snapshot_values ORDER BY month`: {
			"bank|2026-01|500|-", "bank|2026-02|500|2026-01"},
		`SELECT item_id || '|' || month FROM ledger_confirmed_snapshot_suggestions`:               {"bank|2026-02"},
		`SELECT concat_ws('|', fund_id, effective_from, holdings) FROM ledger_skarbonka_holdings`: {`fwn|2026-03|["bank","save"]`},
		`SELECT month FROM ledger_finished_months`:                                                {"2026-01"},
		`SELECT concat_ws('|', item_id, month, difference_grosz) FROM ledger_reviewed_balances`:   {"fwn|2026-01|-5"},
		`SELECT concat_ws('|', item_id, month, note) FROM ledger_reconciliation_notes`:            {"fwn|2026-01|Zwrot"},
		`SELECT concat_ws('|', id, name, active_from, direction, position) FROM ledger_budget_entries ORDER BY position`: {
			"monthly-amount|Kwota miesięczna|0001-01|expense|1", "live|Wpłata|2026-01|expense|2", "old|Dawna wpłata|2025-12|expense|3"},
		`SELECT concat_ws('|', entry_id, effective_from, kind, coalesce(default_amount_grosz, '-'), coalesce(payday, '-'))
			FROM ledger_budget_rules ORDER BY entry_id`: {"live|2026-01|fixed|100|friday", "monthly-amount|0001-01|variable|-|-", "old|2025-12|variable|-|-"},
		`SELECT entry_id || '|' || month FROM ledger_budget_retirements`: {"live|2027-01"},
		`SELECT concat_ws('|', entry_id, month, planned_override_grosz, recorded_amount_grosz, reviewed_proposal_grosz)
			FROM ledger_budget_amounts`: {"live|2026-01|7|8|9"},
		`SELECT concat_ws('|', entry_id, effective_from, destination_id) FROM ledger_contribution_links ORDER BY entry_id`: {
			"live|2026-01|fwn", "old|2025-12|trip"},
		`SELECT entry_id FROM ledger_imported_entries`: {"old"},
		recorded: {"live|2026-01|fwn"},
		// Only months with a legible total of Salda.
		`SELECT month FROM ledger_excel_total_months`: {"2025-10"},
		`SELECT concat_ws('|', fund_id, effective_from, holdings, until) FROM ledger_skarbonka_holding_periods ORDER BY fund_id, effective_from`: {
			`fwn|2026-01|["bank"]|2026-03`, `fwn|2026-03|["bank","save"]|9999-13`, `trip|2026-01|[]|2026-05`},
		`SELECT name FROM sqlite_schema WHERE type IN ('table', 'view', 'index', 'trigger') AND name NOT LIKE 'sqlite_%'
			AND name NOT LIKE 'ledger_%' AND name NOT LIKE 'plans_%' AND name NOT LIKE 'platform_%' ORDER BY name`: {"cutover_sign_offs", "history_imports"},
	})

	// An entry's amounts go where its latest link says, and an imported entry's only where
	// the link of that same month does.
	exec(t, db, `INSERT INTO ledger_budget_amounts (entry_id, month, recorded_amount_grosz) VALUES
		('live', '2026-02', 1), ('old', '2025-12', 1), ('old', '2026-02', 1), ('live', '2026-03', NULL)`)
	requireColumns(map[string][]string{recorded: {"live|2026-01|fwn", "live|2026-02|fwn", "old|2025-12|trip", "old|2026-02|none"}})
	exec(t, db, `UPDATE ledger_budget_amounts SET recorded_amount_grosz = 2 WHERE month = '2026-03'`)
	exec(t, db, `UPDATE ledger_budget_amounts SET recorded_amount_grosz = NULL WHERE month = '2026-02'`)
	requireColumns(map[string][]string{recorded: {"live|2026-01|fwn", "live|2026-03|fwn", "old|2025-12|trip"}})
}
