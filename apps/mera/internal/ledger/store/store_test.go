package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/store"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

var (
	_ app.Store      = (*store.Store)(nil)
	_ app.UnitOfWork = (*database.Transactions)(nil)
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func requireEqual(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

// require checks what a read returns.
func require[T any](t *testing.T, want T) func(got T, err error) {
	return func(got T, err error) {
		t.Helper()
		must(t, err)
		requireEqual(t, got, want)
	}
}

// requireJoined runs use, which calls every method of a part of the store, in a transaction
// that is rolled back. Mera has one connection, so a method that queried outside the
// transaction would wait until the deadline. Its write would also outlive the rollback,
// which the caller checks.
func requireJoined(t *testing.T, db *sql.DB, use func(ctx context.Context)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	undo := errors.New("undo")
	err := database.NewTransactions(db).InTransaction(ctx, func(ctx context.Context) error {
		use(ctx)
		return undo
	})
	if !errors.Is(err, undo) {
		t.Fatal(err)
	}
}

// original is the entry that every budget starts with.
var original = domain.BudgetEntry{
	ID: domain.OriginalEntryID, Name: "Kwota miesięczna", Direction: domain.Expense, ActiveFrom: "0001-01", Position: 1,
	Rules: []domain.DatedRule{{From: "0001-01", Rule: domain.Rule{Kind: domain.Variable}}},
}

// opłaty is the opłaty entry, which every budget has too.
var opłaty = domain.BudgetEntry{
	ID: domain.BillsEntryID, Name: "Opłaty miesięczne", Direction: domain.Expense, ActiveFrom: "2026-12", Position: 2,
	Rules: []domain.DatedRule{{From: "2026-12", Rule: domain.Rule{Kind: domain.Fixed}}},
}

func TestBudgetKeepsItsEntriesAndAmountsAndJoinsTransactions(t *testing.T) {
	db := openDB(t)
	_, err := db.Exec(`
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('fwn', 'FWN', 'fund', '2026-01'), ('fwd', 'FWD', 'fund', '2026-01')`)
	must(t, err)
	ledger := store.New(db)
	variable := domain.DatedRule{From: "2026-01", Rule: domain.Rule{Kind: domain.Variable}}
	weekly := domain.DatedRule{From: "2026-03", Rule: domain.Rule{Kind: domain.Fixed, DefaultAmountGrosz: new(int64(5)), Payday: new("friday")}}
	use := func(ctx context.Context) {
		for _, id := range []string{"rent", "savings", "fees"} {
			must(t, ledger.AddEntry(ctx, domain.BudgetEntry{ID: id, Name: id, Direction: domain.Expense, ActiveFrom: "2026-01", Rules: []domain.DatedRule{variable}}))
		}
		must(t, ledger.SaveRule(ctx, "rent", domain.DatedRule{From: "2026-03", Rule: domain.Rule{Kind: domain.Fixed, DefaultAmountGrosz: new(int64(4))}}))
		must(t, ledger.SaveRule(ctx, "rent", weekly))
		must(t, ledger.RenameEntry(ctx, "rent", "Czynsz"))
		must(t, ledger.SetEntryPlaces(ctx, []domain.Place{{ID: "savings", Position: 3}, {ID: "rent", Position: 4}}))
		must(t, ledger.SaveDestination(ctx, "savings", domain.DatedDestination{From: "2026-01", ItemID: new("fwn")}))
		must(t, ledger.SaveDestination(ctx, "savings", domain.DatedDestination{From: "2026-02", ItemID: new("fwn")}))
		must(t, ledger.SaveDestination(ctx, "savings", domain.DatedDestination{From: "2026-02"}))

		must(t, ledger.SaveRecorded(ctx, "savings", "2026-01", new(int64(100)), domain.Recording{ItemID: new("fwn"), Day: "2026-01-31"}))
		must(t, ledger.SaveRecorded(ctx, "savings", "2026-01", new(int64(100)), domain.Recording{ItemID: new("fwd"), Day: "2026-01-01"}))
		must(t, ledger.SaveOverride(ctx, "savings", "2026-01", new(int64(80))))
		must(t, ledger.SaveRecorded(ctx, "savings", "2026-02", new(int64(1)), domain.Recording{ItemID: new("fwn"), Day: "2026-02-01"}))
		must(t, ledger.SaveRecorded(ctx, "savings", "2026-02", nil, domain.Recording{ItemID: new("fwn"), Day: "2026-02-01"}))
		must(t, ledger.SaveOverride(ctx, "fees", "2026-01", new(int64(7))))
		must(t, ledger.SaveRecorded(ctx, "fees", "2026-02", new(int64(7)), domain.Recording{ItemID: new("fwn"), Day: "2026-02-01"}))
		must(t, ledger.ClearAmounts(ctx, "fees", "2026-02"))
		must(t, ledger.RetireEntry(ctx, "fees", "2026-02"))

		require(t, domain.BudgetEntries{
			original, opłaty,
			{ID: "savings", Name: "savings", Direction: domain.Expense, ActiveFrom: "2026-01", Position: 3, Rules: []domain.DatedRule{variable},
				Destinations: []domain.DatedDestination{{From: "2026-01", ItemID: new("fwn")}, {From: "2026-02"}}},
			{ID: "rent", Name: "Czynsz", Direction: domain.Expense, ActiveFrom: "2026-01", Position: 4, Rules: []domain.DatedRule{variable, weekly}},
			{ID: "fees", Name: "fees", Direction: domain.Expense, ActiveFrom: "2026-01", RetiredFrom: new("2026-02"), Position: 5, Rules: []domain.DatedRule{variable}},
		})(ledger.BudgetEntries(ctx))
		january := domain.EntryAmounts{PlannedOverrideGrosz: new(int64(80)), RecordedAmountGrosz: new(int64(100)), RecordedDestinationID: new("fwn")}
		require(t, map[string]domain.EntryAmounts{"savings": january, "fees": {PlannedOverrideGrosz: new(int64(7))}})(ledger.EntryAmounts(ctx, "2026-01"))
		require(t, map[string]domain.EntryAmounts{"savings": {}, "fees": {}})(ledger.EntryAmounts(ctx, "2026-02"))
		must(t, ledger.MoveRecorded(ctx, "savings", "2026-01", new("fwd")))
		january.RecordedDestinationID = new("fwd")
		require(t, map[string]domain.EntryAmounts{"savings": january, "fees": {PlannedOverrideGrosz: new(int64(7))}})(ledger.EntryAmounts(ctx, "2026-01"))
		// An amount recorded again stays where it went, on its day. A cleared one goes nowhere.
		must(t, ledger.DescribeRecorded(ctx, "savings", "2026-01", "2026-01-30", "Premia"))
		must(t, ledger.SaveRecorded(ctx, "savings", "2026-01", new(int64(100)), domain.Recording{ItemID: new("fwn"), Day: "2026-01-01"}))
		require(t, domain.Transactions{{ID: "savings", ItemID: "fwd", Day: "2026-01-30", AmountGrosz: 100, Description: "Premia",
			Contribution: &domain.Contribution{EntryID: "savings", EntryName: "savings"}}})(ledger.Transactions(ctx))
		require(t, true)(ledger.HasAmountsAfter(ctx, "fees", "2025-12"))
		require(t, false)(ledger.HasAmountsAfter(ctx, "fees", "2026-01"))
		// Neither a cleared amount nor a plan is a recorded one.
		require(t, []string{"2026-01"})(ledger.RecordedMonths(ctx, "savings"))
		require(t, []string(nil))(ledger.RecordedMonths(ctx, "fees"))
	}
	requireJoined(t, db, use)
	require(t, domain.BudgetEntries{original, opłaty})(ledger.BudgetEntries(t.Context()))
	use(t.Context())
}

func TestImportedEntriesAreMarked(t *testing.T) {
	db := openDB(t)
	_, err := db.Exec(`INSERT INTO ledger_imported_entries VALUES (?)`, domain.OriginalEntryID)
	must(t, err)
	imported := original
	imported.Imported = true
	require(t, domain.BudgetEntries{imported, opłaty})(store.New(db).BudgetEntries(t.Context()))
}

func TestSaldaKeepsItsItemsAndTransactionsAndJoinsTransactions(t *testing.T) {
	db := openDB(t)
	_, err := db.Exec(`INSERT INTO ledger_excel_total_months (month) VALUES ('2025-11'), ('2025-12')`)
	must(t, err)
	ledger := store.New(db)
	target := domain.Target{AmountGrosz: new(int64(600000)), Month: new("2027-05"), Note: "Dach"}
	use := func(ctx context.Context) {
		must(t, ledger.AddItem(ctx, domain.SaldaItem{ID: "bank", Name: "Bank", Kind: domain.Account, ActiveFrom: "2026-01"}))
		must(t, ledger.AddItem(ctx, domain.SaldaItem{ID: "fwn", Name: "FWN", Kind: domain.Skarbonka, ActiveFrom: "2026-01", AccountID: new("bank")}))
		must(t, ledger.AddItem(ctx, domain.SaldaItem{ID: "home", Name: "Dom", Kind: domain.Asset, ActiveFrom: "2026-01"}))
		must(t, ledger.RenameItem(ctx, "bank", "Konto"))
		must(t, ledger.SaveTarget(ctx, "fwn", target))
		must(t, ledger.SetItemPlaces(ctx, []domain.Place{{ID: "fwn", Position: 1}, {ID: "bank", Position: 2}}))
		must(t, ledger.RetireItem(ctx, "home", "2026-03"))
		must(t, ledger.SaveHoldings(ctx, "fwn", "2026-02", []string{"bank"}))
		must(t, ledger.SaveHoldings(ctx, "fwn", "2026-02", []string{"bank", "deposit"}))
		require(t, domain.SaldaItems{
			{ID: "fwn", Name: "FWN", Kind: domain.Skarbonka, ActiveFrom: "2026-01", AccountID: new("bank"), Target: target, Position: 1},
			{ID: "bank", Name: "Konto", Kind: domain.Account, ActiveFrom: "2026-01", Position: 2},
			{ID: "home", Name: "Dom", Kind: domain.Asset, ActiveFrom: "2026-01", RetiredFrom: new("2026-03"), Position: 3},
		})(ledger.SaldaItems(ctx))
		require(t, domain.HoldingPeriods{
			{SkarbonkaID: "fwn", From: "2026-01", Until: "2026-02", HoldingIDs: []string{"bank"}},
			{SkarbonkaID: "fwn", From: "2026-02", Until: "9999-13", HoldingIDs: []string{"bank", "deposit"}},
		})(ledger.HoldingPeriods(ctx))

		require(t, []domain.Item{
			{ID: "fwn", Name: "FWN", Kind: domain.Skarbonka, HoldingIDs: []string{"bank", "deposit"}, Target: target},
			{ID: "bank", Name: "Konto", Kind: domain.Account},
			{ID: "home", Name: "Dom", Kind: domain.Asset},
		})(ledger.ItemsIn(ctx, "2026-02"))
		require(t, []domain.Item{
			{ID: "fwn", Name: "FWN", Kind: domain.Skarbonka, HoldingIDs: []string{"bank", "deposit"}, Target: target},
			{ID: "bank", Name: "Konto", Kind: domain.Account},
		})(ledger.ItemsIn(ctx, "2026-03"))
		require(t, []domain.Item(nil))(ledger.ItemsIn(ctx, "2025-12"))

		require(t, true)(ledger.HasOnlyExcelTotals(ctx, "2025-12"))
		require(t, false)(ledger.HasOnlyExcelTotals(ctx, "2025-10"))

		first := domain.Transaction{ID: "z", ItemID: "fwn", Day: "2026-01-01", IsOpening: true}
		repair := domain.Transaction{ID: "a", ItemID: "fwn", Day: "2026-03-31", AmountGrosz: -5, Description: "Auto"}
		other := domain.Transaction{ID: "m", ItemID: "bank", Day: "2026-02-01", AmountGrosz: 7, IsOpening: true}
		gone := domain.Transaction{ID: "gone", ItemID: "bank", Day: "2026-02-01", AmountGrosz: 7}
		for _, each := range []domain.Transaction{first, repair, gone, other} {
			must(t, ledger.SaveTransaction(ctx, each))
		}
		repair.Day, repair.AmountGrosz, repair.Description = "2026-02-02", -6, "Rower"
		must(t, ledger.SaveTransaction(ctx, repair))
		must(t, ledger.DeleteTransaction(ctx, "gone"))
		must(t, ledger.SaveRecorded(ctx, domain.OriginalEntryID, "2026-02", new(int64(20)), domain.Recording{ItemID: new("fwn"), Day: "2026-02-15"}))
		must(t, ledger.SaveRecorded(ctx, domain.OriginalEntryID, "2026-03", new(int64(30)), domain.Recording{Day: "2026-03-01"}))

		must(t, ledger.SaveCheckedBalance(ctx, "bank", "2026-02", 7))
		must(t, ledger.SaveCheckedBalance(ctx, "bank", "2026-02", -8))
		must(t, ledger.SaveCheckedBalance(ctx, "fwn", "2026-02", 0))
		must(t, ledger.SaveCheckedBalance(ctx, "bank", "2026-03", 9))
		require(t, map[string]int64{"bank": -8, "fwn": 0})(ledger.CheckedBalances(ctx, "2026-02"))
		require(t, map[string]int64{})(ledger.CheckedBalances(ctx, "2026-01"))

		require(t, domain.Transactions{
			{ID: domain.OriginalEntryID, ItemID: "fwn", Day: "2026-02-15", AmountGrosz: 20,
				Contribution: &domain.Contribution{EntryID: domain.OriginalEntryID, EntryName: original.Name}},
			first, repair, other,
		})(ledger.Transactions(ctx))
	}
	requireJoined(t, db, use)
	require(t, domain.SaldaItems(nil))(ledger.SaldaItems(t.Context()))
	use(t.Context())
}

func TestAPairIsStoredWholeOrNotAtAll(t *testing.T) {
	db := openDB(t)
	_, err := db.Exec(`
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('bank', 'Konto', 'account', '2026-01'), ('loan', 'Kredyt', 'liability', '2026-01')`)
	must(t, err)
	ledger := store.New(db)
	store := func(change func(ctx context.Context) error) error {
		return database.NewTransactions(db).InTransaction(t.Context(), change)
	}
	paid := domain.Transaction{ID: "z", ItemID: "bank", Day: "2026-02-01", AmountGrosz: -5, Pair: domain.Pair{ID: "a", ItemID: "loan", AmountGrosz: -5}}
	repaid := domain.Transaction{ID: "a", ItemID: "loan", Day: "2026-02-01", AmountGrosz: -5, Pair: domain.Pair{ID: "z", ItemID: "bank", AmountGrosz: -5}}
	if err := store(func(ctx context.Context) error { return ledger.SaveTransaction(ctx, paid) }); err == nil {
		t.Fatal("one of a pair was stored")
	}
	require(t, domain.Transactions(nil))(ledger.Transactions(t.Context()))
	must(t, store(func(ctx context.Context) error {
		return errors.Join(ledger.SaveTransaction(ctx, paid), ledger.SaveTransaction(ctx, repaid))
	}))
	require(t, domain.Transactions{paid, repaid})(ledger.Transactions(t.Context()))
	if err := store(func(ctx context.Context) error { return ledger.DeleteTransaction(ctx, "a") }); err == nil {
		t.Fatal("one of a pair was deleted")
	}
	must(t, store(func(ctx context.Context) error {
		return errors.Join(ledger.DeleteTransaction(ctx, "a"), ledger.DeleteTransaction(ctx, "z"))
	}))
	require(t, domain.Transactions(nil))(ledger.Transactions(t.Context()))
}

func TestFormerNotesAreOfTheirMonth(t *testing.T) {
	db := openDB(t)
	_, err := db.Exec(`
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('fwn', 'FWN', 'fund', '2026-01');
		INSERT INTO ledger_former_notes (item_id, month, note) VALUES ('fwn', '2026-01', 'Zwrot'), ('fwn', '2026-02', 'Inna')`)
	must(t, err)
	ledger := store.New(db)
	requireJoined(t, db, func(ctx context.Context) {
		require(t, map[string]string{"fwn": "Zwrot"})(ledger.FormerNotes(ctx, "2026-01"))
		require(t, map[string]string{})(ledger.FormerNotes(ctx, "2026-03"))
	})
}

func TestMonthsAreFinishedAndReopenedAndJoinTransactions(t *testing.T) {
	db := openDB(t)
	ledger := store.New(db)
	use := func(ctx context.Context) {
		must(t, ledger.FinishMonth(ctx, "2026-03"))
		// A month can be reopened and finished again.
		for range 2 {
			must(t, ledger.FinishMonth(ctx, "2026-02"))
			require(t, domain.FinishedMonths{"2026-02", "2026-03"})(ledger.FinishedMonths(ctx))
			must(t, ledger.ReopenMonth(ctx, "2026-02"))
			require(t, domain.FinishedMonths{"2026-03"})(ledger.FinishedMonths(ctx))
		}
	}
	requireJoined(t, db, use)
	require(t, domain.FinishedMonths(nil))(ledger.FinishedMonths(t.Context()))
	use(t.Context())
}

func TestAMonthHasOnlyExcelTotalsWhileNothingIsRecordedInIt(t *testing.T) {
	db := openDB(t)
	_, err := db.Exec(`
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('bank', 'Konto', 'account', '2025-01'), ('fwn', 'FWN', 'fund', '2025-01');
		INSERT INTO ledger_transactions (id, item_id, day, amount_grosz, description, is_opening, position) VALUES ('old', 'fwn', '2025-02-01', 5, '', 1, 1);
		INSERT INTO ledger_excel_total_months (month, transaction_ids) VALUES ('2025-01', '[]'), ('2025-02', '["old"]'), ('2025-03', '[]')`)
	must(t, err)
	ledger := store.New(db)
	requireOnlyTotals := func(want ...bool) {
		t.Helper()
		for i, month := range []string{"2025-01", "2025-02", "2025-03"} {
			require(t, want[i])(ledger.HasOnlyExcelTotals(t.Context(), month))
		}
	}
	requireOnlyTotals(true, true, true)
	made := domain.Transaction{ID: "new", ItemID: "bank", Day: "2025-01-31", AmountGrosz: 7, IsOpening: true}
	must(t, ledger.SaveTransaction(t.Context(), made))
	requireOnlyTotals(false, true, true)
	made.Day = "2025-02-28"
	must(t, ledger.SaveTransaction(t.Context(), made))
	requireOnlyTotals(true, false, true)
	must(t, ledger.DeleteTransaction(t.Context(), "new"))
	requireOnlyTotals(true, true, true)
	// A balance that was set counts too, until its item is gone from the month.
	must(t, ledger.SaveCheckedBalance(t.Context(), "bank", "2025-03", 0))
	requireOnlyTotals(true, true, false)
	must(t, ledger.RetireItem(t.Context(), "bank", "2025-03"))
	requireOnlyTotals(true, true, true)
}

// failing is a store that can't save a transaction, which is the last thing setting an
// amount and adding an item without holdings do.
type failing struct{ *store.Store }

var errDisk = errors.New("disk full")

func (failing) SaveTransaction(context.Context, domain.Transaction) error { return errDisk }

func TestAnAmountAndANewItemAreStoredWholeOrNotAtAll(t *testing.T) {
	db := openDB(t)
	_, err := db.Exec(`
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES ('home', 'Dom', 'asset', '2026-01');
		INSERT INTO ledger_excel_total_months (month) VALUES ('2026-01')`)
	must(t, err)
	ledger := store.New(db)
	salda := func(from app.Store) *app.Salda { return app.NewSalda(from, database.NewTransactions(db)) }
	change := func(salda *app.Salda) []error {
		return []error{
			salda.SetAmount(t.Context(), "2026-01", 5, domain.Transaction{ID: "first", ItemID: "home", Day: "2026-01-31"}),
			salda.Add(t.Context(), "cash", domain.NewItem{Name: "Gotówka", Kind: domain.Cash, ActiveFrom: "2026-01"}),
		}
	}
	for _, err := range change(salda(failing{ledger})) {
		requireEqual(t, errors.Is(err, errDisk), true)
	}
	require(t, true)(ledger.HasOnlyExcelTotals(t.Context(), "2026-01"))
	require(t, map[string]int64{})(ledger.CheckedBalances(t.Context(), "2026-01"))
	items, err := ledger.SaldaItems(t.Context())
	must(t, err)
	requireEqual(t, len(items), 1)

	requireEqual(t, change(salda(ledger)), []error{nil, nil})
	require(t, false)(ledger.HasOnlyExcelTotals(t.Context(), "2026-01"))
	require(t, map[string]int64{"home": 5})(ledger.CheckedBalances(t.Context(), "2026-01"))
	transactions, err := ledger.Transactions(t.Context())
	must(t, err)
	requireEqual(t, len(transactions), 2)
}
