package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/plans/store"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

var (
	_ app.FWNStore     = (*store.FWN)(nil)
	_ app.BillStore    = (*store.Bills)(nil)
	_ app.Transactions = (*database.Transactions)(nil)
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

// requireJoined runs use, which calls every method of a store, in a transaction that is
// rolled back. Mera has one connection, so a method that queried outside the transaction
// would wait until the deadline. Its write would also outlive the rollback, which the
// caller checks.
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

func requireEqual(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestFWNKeepsEachYearsExpensesAndJoinsTransactions(t *testing.T) {
	db := openDB(t)
	fwn := store.NewFWN(db)
	tyres := domain.FWNExpense{ID: "tyres", Kind: domain.FWNRecurring, Name: "Opony", AmountGrosz: 100}
	trip := domain.FWNExpense{ID: "trip", Kind: domain.FWNOneOff, Name: "Wyjazd", AmountGrosz: 200}
	use := func(ctx context.Context) {
		must(t, fwn.AddFWNExpense(ctx, 2026, tyres))
		must(t, fwn.AddFWNExpense(ctx, 2026, trip))
		must(t, fwn.AddFWNExpense(ctx, 2027, tyres))
		must(t, fwn.SetFWNPlaces(ctx, 2026, []domain.Place{{ID: "trip", Position: 1}, {ID: "tyres", Position: 2}}))
		must(t, fwn.SaveFWNExpense(ctx, 2026, domain.FWNExpense{ID: "tyres", Name: "Opony zimowe", AmountGrosz: 300}))
		must(t, fwn.DeleteFWNExpense(ctx, 2027, "trip"))
		got, err := fwn.FWNExpenses(ctx, 2026)
		must(t, err)
		requireEqual(t, got, domain.FWNExpenses{
			{ID: "trip", Kind: domain.FWNOneOff, Name: "Wyjazd", AmountGrosz: 200, Position: 1},
			{ID: "tyres", Kind: domain.FWNRecurring, Name: "Opony zimowe", AmountGrosz: 300, Position: 2},
		})
		got, err = fwn.FWNExpenses(ctx, 2027)
		must(t, err)
		requireEqual(t, got, domain.FWNExpenses{{ID: "tyres", Kind: domain.FWNRecurring, Name: "Opony", AmountGrosz: 100, Position: 1}})
	}
	requireJoined(t, db, use)
	left, err := fwn.FWNExpenses(t.Context(), 2026)
	must(t, err)
	requireEqual(t, left, domain.FWNExpenses(nil))
	use(t.Context())
}

func TestBillsKeepTheirChargesAndLinksAndJoinTransactions(t *testing.T) {
	db := openDB(t)
	_, err := db.Exec(`INSERT INTO ledger_snapshot_items (id, name, kind, active_from, retired_from) VALUES ('lipabank', 'LipaBank', 'account', '2026-01', '2026-05')`)
	must(t, err)
	lipabank := &domain.SaldaItem{ID: "lipabank", Name: "LipaBank", Kind: "account", RetiredFrom: new("2026-05")}
	bills := store.NewBills(db)
	water := domain.Bill{ID: "water", BillPlan: domain.BillPlan{Name: "Woda", PaymentMethod: domain.PaidManually,
		Charges: []domain.BillCharge{{Month: time.March, AmountGrosz: 100}}, LinkedItemID: new("lipabank")}}
	lessons := domain.BillPlan{Name: "Lekcje", PaymentMethod: domain.PaidManually,
		Weekly: &domain.WeeklySchedule{Weekday: "saturday", AmountGrosz: 5000, Months: []time.Month{time.January, time.May}}}
	use := func(ctx context.Context) {
		item, err := bills.SaldaItem(ctx, "lipabank")
		must(t, err)
		requireEqual(t, item, lipabank)
		item, err = bills.SaldaItem(ctx, "nope")
		must(t, err)
		requireEqual(t, item, (*domain.SaldaItem)(nil))

		must(t, bills.AddBill(ctx, domain.Bill{ID: "power", BillPlan: domain.BillPlan{Name: "Prąd", PaymentMethod: domain.PaidAutomatically, Charges: []domain.BillCharge{{Month: time.May, AmountGrosz: 1}}}}))
		must(t, bills.AddBill(ctx, water))
		must(t, bills.AddBill(ctx, domain.Bill{ID: "gas", BillPlan: domain.BillPlan{Name: "Gaz", PaymentMethod: domain.PaidAutomatically, Charges: []domain.BillCharge{{Month: time.May, AmountGrosz: 1}}}}))
		power := domain.BillPlan{Name: "Energia", PaymentMethod: domain.PaidManually, Charges: []domain.BillCharge{{Month: time.May, AmountGrosz: 5}}, PaymentDay: new(10)}
		must(t, bills.SaveBill(ctx, domain.Bill{ID: "power", BillPlan: power}))
		// A saved schedule replaces the one before it, whatever its kind.
		must(t, bills.AddBill(ctx, domain.Bill{ID: "lessons", BillPlan: power}))
		must(t, bills.SaveBill(ctx, domain.Bill{ID: "lessons", BillPlan: lessons}))
		must(t, bills.SetBillPlaces(ctx, []domain.Place{{ID: "water", Position: 1}, {ID: "power", Position: 2}}))
		must(t, bills.DeleteBill(ctx, "gas"))
		got, err := bills.Bills(ctx)
		must(t, err)
		linked := water
		linked.LinkedItem, linked.Position = lipabank, 1
		requireEqual(t, got, domain.Bills{linked, {ID: "power", BillPlan: power, Position: 2}, {ID: "lessons", BillPlan: lessons, Position: 4}})
	}
	requireJoined(t, db, use)
	left, err := bills.Bills(t.Context())
	must(t, err)
	requireEqual(t, left, domain.Bills(nil))
	use(t.Context())
}
