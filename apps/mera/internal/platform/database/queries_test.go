package database_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

type place struct {
	ID       string
	Position int64
}

func TestQueriesJoinTheTransactionTheirContextCarries(t *testing.T) {
	db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	positions := func(ctx context.Context) ([]string, error) {
		return database.QueryAll(ctx, db, "items", func(rows *sql.Rows) (string, error) {
			var item string
			return item, rows.Scan(&item)
		}, `SELECT id FROM ledger_snapshot_items ORDER BY position`)
	}
	refused := errors.New("refused")

	// Mera has one connection, which the transaction holds: a query that didn't join it
	// would wait for the transaction forever.
	err = database.NewTransactions(db).InTransaction(t.Context(), func(ctx context.Context) error {
		for _, id := range []string{"a", "b"} {
			if err := database.Exec(ctx, db, "adding an item", `INSERT INTO ledger_snapshot_items (id, name, kind, active_from) VALUES (?, ?, 'cash', '2026-01')`, id, id); err != nil {
				return err
			}
		}
		places := []place{{"a", 2}, {"b", 1}}
		if err := database.SetPlaces(ctx, db, places, "ordering items", `UPDATE ledger_snapshot_items SET position = ? WHERE id = ?`); err != nil {
			return err
		}
		if got, err := positions(ctx); err != nil || !slices.Equal(got, []string{"b", "a"}) {
			t.Errorf("inside the transaction: %v, %v", got, err)
		}
		return refused
	})

	if !errors.Is(err, refused) {
		t.Fatalf("InTransaction = %v", err)
	}
	if got, err := positions(t.Context()); err != nil || len(got) != 0 {
		t.Errorf("after the rollback: %v, %v", got, err)
	}
}
