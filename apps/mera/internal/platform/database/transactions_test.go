package database_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

func TestATransactionStoresWorkWholeOrNotAtAll(t *testing.T) {
	db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	transactions := database.NewTransactions(db)
	finish := func(ctx context.Context, month string) error {
		_, err := database.Connection(ctx, db).ExecContext(ctx, `INSERT INTO ledger_finished_months VALUES (?)`, month)
		return err
	}
	refused := errors.New("refused")

	// The inner transaction is part of the outer one: alone, it would wait for it forever.
	nested := func(end error) error {
		return transactions.InTransaction(t.Context(), func(ctx context.Context) error {
			if err := finish(ctx, "2026-01"); err != nil {
				return err
			}
			if err := transactions.InTransaction(ctx, func(ctx context.Context) error { return finish(ctx, "2026-02") }); err != nil {
				return err
			}
			return end
		})
	}

	if err := nested(refused); !errors.Is(err, refused) {
		t.Fatalf("InTransaction = %v, want the error of its work", err)
	}
	if got := column(t, db, `SELECT month FROM ledger_finished_months`); len(got) != 0 {
		t.Errorf("refused work stored %q", got)
	}
	if err := nested(nil); err != nil {
		t.Fatal(err)
	}
	if got := column(t, db, `SELECT month FROM ledger_finished_months ORDER BY month`); !slices.Equal(got, []string{"2026-01", "2026-02"}) {
		t.Errorf("stored %q, want both months", got)
	}
}
