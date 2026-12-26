package database_test

import (
	"slices"
	"testing"
)

// TestRemainderEntriesBecomeVariableOnes migrates a populated database at the version before,
// with remainder entries that have a destination and none, each with a recorded and a blank
// amount, and an imported one.
func TestRemainderEntriesBecomeVariableOnes(t *testing.T) {
	db, before, after := migrateRows(t, 11, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('fwn', 'FWN', 'fund', '2025-01'), ('kitchen', 'Kuchnia', 'fund', '2025-01');
		INSERT INTO ledger_transactions (id, item_id, day, amount_grosz, description, is_opening, position) VALUES ('first', 'fwn', '2025-01-01', 1000, '', 1, 1);
		INSERT INTO ledger_budget_entries (id, name, active_from, direction, position) VALUES
			('salary', 'Pensja', '2026-01', 'income', 5), ('rest', 'Nadwyżka', '2026-01', 'expense', 2),
			('plain', 'Reszta', '2026-03', 'expense', 4), ('old', 'Z Excela', '2025-12', 'expense', 3);
		INSERT INTO ledger_budget_rules (entry_id, effective_from, kind, default_amount_grosz, payday) VALUES
			('salary', '2026-01', 'fixed', 500000, NULL), ('salary', '2026-02', 'fixed', 9000, 'friday'),
			('rest', '2026-01', 'remainder', NULL, NULL), ('rest', '2026-03', 'fixed', 700, NULL),
			('plain', '2026-03', 'remainder', NULL, NULL), ('old', '2025-12', 'remainder', NULL, NULL);
		INSERT INTO ledger_imported_entries VALUES ('old');
		INSERT INTO ledger_contribution_links VALUES ('rest', '2026-01', 'fwn'), ('rest', '2026-02', 'kitchen');
		INSERT INTO ledger_budget_amounts (entry_id, month, planned_override_grosz, recorded_amount_grosz, reviewed_proposal_grosz) VALUES
			('salary', '2026-01', NULL, 500000, NULL), ('rest', '2026-01', NULL, 22000, 25000), ('rest', '2026-02', NULL, NULL, NULL),
			('rest', '2026-03', 800, 0, NULL), ('plain', '2026-03', NULL, -5, 0), ('plain', '2026-04', NULL, NULL, 300), ('old', '2025-12', 12300, 12000, NULL);
		INSERT INTO ledger_recorded_destinations VALUES
			('salary', '2026-01', NULL, '2026-01-31', ''), ('rest', '2026-01', 'fwn', '2026-01-10', 'Premia'), ('rest', '2026-03', 'kitchen', '2026-03-02', ''),
			('plain', '2026-03', NULL, '2026-03-31', ''), ('old', '2025-12', 'fwn', '2025-12-31', '');
		INSERT INTO ledger_finished_months VALUES ('2025-12'), ('2026-01')`)
	// The two tables that change are compared below.
	for _, table := range []string{"ledger_budget_rules", "ledger_budget_amounts"} {
		delete(before, table)
	}
	expectRowsKept(t, before, after)
	for query, want := range map[string][]string{
		`SELECT concat_ws('|', entry_id, effective_from, kind, default_amount_grosz, payday) AS row FROM ledger_budget_rules ORDER BY row`: {
			"monthly-amount|0001-01|variable", "old|2025-12|variable", "plain|2026-03|variable",
			"rest|2026-01|variable", "rest|2026-03|fixed|700", "salary|2026-01|fixed|500000", "salary|2026-02|fixed|9000|friday",
		},
		`SELECT concat_ws('|', entry_id, month, coalesce(planned_override_grosz, '-'), coalesce(recorded_amount_grosz, '-')) AS row FROM ledger_budget_amounts ORDER BY row`: {
			"old|2025-12|12300|12000", "plain|2026-03|-|-5", "plain|2026-04|-|-", "rest|2026-01|-|22000", "rest|2026-02|-|-", "rest|2026-03|800|0", "salary|2026-01|-|500000",
		},
		`SELECT item_id || '|' || sum(amount) FROM (
			SELECT item_id, amount_grosz AS amount FROM ledger_transactions
			UNION ALL SELECT destination_id, recorded_amount_grosz FROM ledger_recorded_destinations JOIN ledger_budget_amounts USING (entry_id, month)
		) WHERE item_id IS NOT NULL GROUP BY item_id ORDER BY item_id`: {"fwn|35000", "kitchen|0"},
		`SELECT name FROM pragma_table_info('ledger_budget_amounts')`: {"entry_id", "month", "planned_override_grosz", "recorded_amount_grosz"},
	} {
		if got := column(t, db, query); !slices.Equal(got, want) {
			t.Errorf("%s\n= %q, want %q", query, got, want)
		}
	}

	for name, values := range map[string]string{
		"a remainder":                 `('salary', '2026-05', 'remainder', NULL, NULL)`,
		"a variable one with a plan":  `('salary', '2026-05', 'variable', 5, NULL)`,
		"a variable one with a day":   `('salary', '2026-05', 'variable', NULL, 'friday')`,
		"a second one from the month": `('salary', '2026-01', 'variable', NULL, NULL)`,
		"one of no entry":             `('missing', '2026-05', 'variable', NULL, NULL)`,
	} {
		if _, err := db.Exec(`INSERT INTO ledger_budget_rules VALUES ` + values); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	exec(t, db, `INSERT INTO ledger_budget_rules VALUES ('salary', '2026-05', 'variable', NULL, NULL), ('salary', '2026-06', 'fixed', NULL, NULL)`)
}
