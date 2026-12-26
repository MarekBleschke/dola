package database_test

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

const (
	// convertedTransactions leaves out the IDs, which the opening transactions and the
	// differences get at random.
	convertedTransactions = `SELECT concat_ws('|', item_id, day, amount_grosz, description, iif(is_opening, 'opening', '-'))
		FROM ledger_transactions ORDER BY item_id, substr(day, 1, 7), is_opening DESC, position`
	formerNotes = `SELECT concat_ws('|', item_id, month, note) FROM ledger_former_notes ORDER BY item_id, month`
)

// TestTypedBalancesBecomeTransactions converts a populated database at version 7. The
// expected amounts are worked out by hand from the rows above them.
func TestTypedBalancesBecomeTransactions(t *testing.T) {
	longest := strings.Repeat("ż", 500)
	for name, tt := range map[string]struct {
		rows         string
		transactions []string
		notes        []string
	}{
		"a gap, and months without a difference": {`
			INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('bank', 'Konto', 'account', '2025-12');
			INSERT INTO ledger_snapshot_values VALUES ('bank', '2026-01', 1000, NULL), ('bank', '2026-03', 1500, NULL),
				('bank', '2026-04', 1500, NULL), ('bank', '2026-05', 1200, NULL);
			INSERT INTO ledger_reconciliation_notes VALUES ('bank', '2026-03', ' Premia ')`,
			[]string{"bank|2026-01-01|1000||opening", "bank|2026-03-31|500|Premia|-", "bank|2026-05-31|-300||-"}, nil},
		"contributions and balance changes, before the first balance and since": {`
			INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('fwn', 'FWN', 'fund', '2026-01');
			INSERT INTO ledger_contribution_links VALUES ('monthly-amount', '2026-01', 'fwn');
			INSERT INTO ledger_budget_amounts VALUES ('monthly-amount', '2026-01', NULL, 100, NULL), ('monthly-amount', '2026-02', NULL, 200, NULL),
				('monthly-amount', '2026-03', NULL, 50, NULL), ('monthly-amount', '2026-05', NULL, 9, NULL);
			INSERT INTO ledger_balance_changes VALUES ('z', 'fwn', '2026-03', 5, 'Zwrot', 2), ('a', 'fwn', '2026-03', -7, '', 3),
				('early', 'fwn', '2026-01', -30, 'Auto', 1), ('later', 'fwn', '2026-06', -4, '', 4);
			INSERT INTO ledger_snapshot_values VALUES ('fwn', '2026-02', 250, NULL), ('fwn', '2026-03', 298, NULL), ('fwn', '2026-04', 300, NULL)`,
			// The opening one is 250 less 300 contributed, plus the 30 taken out.
			[]string{"fwn|2026-01-31|-30|Auto|-", "fwn|2026-02-01|-20||opening", "fwn|2026-03-31|5|Zwrot|-", "fwn|2026-03-31|-7||-",
				"fwn|2026-04-30|2||-", "fwn|2026-06-30|-4||-"}, nil},
		"reused valuations": {`
			INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('home', 'Dom', 'asset', '2026-01');
			INSERT INTO ledger_snapshot_values VALUES ('home', '2026-01', 5000, NULL), ('home', '2026-02', 5000, '2026-01'), ('home', '2026-03', 5100, NULL);
			INSERT INTO ledger_confirmed_snapshot_suggestions VALUES ('home', '2026-02')`,
			[]string{"home|2026-01-01|5000||opening", "home|2026-03-31|100||-"}, nil},
		"a debt": {`
			INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('loan', 'Kredyt', 'liability', '2024-01');
			INSERT INTO ledger_snapshot_values VALUES ('loan', '2024-01', 900, NULL), ('loan', '2024-02', 0, NULL)`,
			[]string{"loan|2024-01-01|900||opening", "loan|2024-02-29|-900||-"}, nil},
		"a retired item, and one without a balance": {`
			INSERT INTO ledger_snapshot_items (id, name, kind, active_from, retired_from) VALUES
				('old', 'Dawne', 'cash', '2026-01', '2026-03'), ('new', 'Nowe', 'cash', '2026-01', NULL);
			INSERT INTO ledger_snapshot_values VALUES ('old', '2026-01', 0, NULL), ('old', '2026-02', 10, NULL)`,
			[]string{"old|2026-01-01|0||opening", "old|2026-02-28|10||-"}, nil},
		"notes": {`
			INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('bank', 'Konto', 'account', '2026-01');
			INSERT INTO ledger_balance_changes VALUES ('fee', 'bank', '2026-03', -1, 'Opłata', 1);
			INSERT INTO ledger_snapshot_values VALUES ('bank', '2026-01', 10, NULL), ('bank', '2026-02', 20, NULL), ('bank', '2026-03', 19, NULL);
			INSERT INTO ledger_reconciliation_notes VALUES ('bank', '2026-01', 'Początek'), ('bank', '2026-02', '` + longest + `'),
				('bank', '2026-03', ' Bez różnicy'), ('bank', '2026-04', 'Bez salda'), ('bank', '2026-05', ' ')`,
			[]string{"bank|2026-01-01|10|Początek|opening", "bank|2026-02-28|10|" + longest + "|-", "bank|2026-03-31|-1|Opłata|-"},
			[]string{"bank|2026-03|Bez różnicy", "bank|2026-04|Bez salda"}},
	} {
		t.Run(name, func(t *testing.T) {
			path, old := databaseAt(t, 7, tt.rows)
			old.Close()
			db := migrated(t, path)
			if got := column(t, db, convertedTransactions); !slices.Equal(got, tt.transactions) {
				t.Errorf("transactions\n= %q, want\n%q", got, tt.transactions)
			}
			if got := column(t, db, formerNotes); !slices.Equal(got, tt.notes) {
				t.Errorf("former notes = %q, want %q", got, tt.notes)
			}
		})
	}
}

func TestTheConversionKeepsEveryOtherRowAndDatesContributions(t *testing.T) {
	db, before, after := migrateRows(t, 7, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from, account_id, position, target_grosz, target_month, note) VALUES
			('bank', 'Konto', 'account', '2026-01', NULL, 1, NULL, NULL, ''), ('fwn', 'FWN', 'fund', '2026-01', 'bank', 2, 700, '2027-01', 'Auto');
		INSERT INTO ledger_skarbonka_holdings VALUES ('fwn', '2026-02', '["bank"]');
		INSERT INTO ledger_finished_months VALUES ('2026-01');
		INSERT INTO ledger_snapshot_values VALUES ('bank', '2026-01', 150000, NULL), ('fwn', '2026-01', 40000, NULL);
		INSERT INTO ledger_contribution_links VALUES ('monthly-amount', '2026-02', 'fwn');
		INSERT INTO ledger_budget_amounts VALUES ('monthly-amount', '2026-01', NULL, 5, NULL), ('monthly-amount', '2026-02', 7, 6, 8), ('monthly-amount', '2026-03', 7, NULL, NULL);
		INSERT INTO plans_fwn_expenses VALUES (2026, 'car', 'recurring', 'Ubezpieczenie', 240000, 1);
		INSERT INTO platform_save_receipts VALUES ('save-1', x'01')`)
	converted := []string{"ledger_snapshot_values", "ledger_confirmed_snapshot_suggestions", "ledger_reviewed_balances",
		"ledger_reconciliation_notes", "ledger_balance_changes"}
	for _, table := range converted {
		if _, stays := after[table]; stays {
			t.Errorf("%s is still there", table)
		}
		delete(before, table)
	}
	expectRowsKept(t, before, after)
	const contributions = `SELECT concat_ws('|', month, coalesce(destination_id, 'none'), day, description) || '|' FROM ledger_recorded_destinations ORDER BY month`
	if got, want := column(t, db, contributions), []string{"2026-01|none|2026-01-31||", "2026-02|fwn|2026-02-28||"}; !slices.Equal(got, want) {
		t.Errorf("contributions = %q, want %q", got, want)
	}

	for name, row := range map[string]string{
		"an unknown item":  `('new', 'nope', '2026-02-01', 1, '', 0, 2)`,
		"zero":             `('new', 'fwn', '2026-02-01', 0, '', 0, 2)`,
		"a second opening": `('new', 'fwn', '2026-02-01', 1, '', 1, 2)`,
		"no description":   `('new', 'fwn', '2026-02-01', 1, NULL, 0, 2)`,
	} {
		if _, err := db.Exec(`INSERT INTO ledger_transactions VALUES ` + row); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestOnlyMonthsWithoutValuesStayExcelTotals(t *testing.T) {
	path, old := databaseAt(t, 7, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('bank', 'Konto', 'account', '2025-01');
		INSERT INTO ledger_snapshot_values VALUES ('bank', '2025-01', 100, NULL), ('bank', '2025-03', 300, NULL);
		INSERT INTO ledger_finished_months VALUES ('2025-01'), ('2025-02'), ('2025-03');
		INSERT INTO ledger_excel_total_months VALUES ('2025-01'), ('2025-02')`)
	old.Close()
	db := migrated(t, path)
	if got := column(t, db, `SELECT month FROM ledger_excel_total_months`); !slices.Equal(got, []string{"2025-02"}) {
		t.Errorf("months with only Excel totals = %q, want February, which has no values", got)
	}
}

func TestTheConversionStopsWhenAFinishedMonthsNetWorthWouldChange(t *testing.T) {
	// February was finished without the account's value, which now carries forward to it.
	path, old := databaseAt(t, 7, `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('bank', 'Konto', 'account', '2026-01'), ('cash', 'Gotówka', 'cash', '2026-01');
		INSERT INTO ledger_snapshot_values VALUES ('bank', '2026-01', 100, NULL), ('cash', '2026-01', 5, NULL), ('cash', '2026-02', 5, NULL);
		INSERT INTO ledger_finished_months VALUES ('2026-02')`)
	columns := columnsByTable(t, old)
	before := rowsByTable(t, old, columns)
	old.Close()
	_, err := database.Migrate(path)
	if err == nil || !strings.Contains(err.Error(), "net_worth_of_finished_months_stays_the_same") {
		t.Fatalf("Migrate = %v, want it to say that net worth would change", err)
	}
	unchanged, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer unchanged.Close()
	// The version too.
	expectRowsKept(t, before, rowsByTable(t, unchanged, columns))
}
