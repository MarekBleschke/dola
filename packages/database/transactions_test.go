package database_test

import (
	"path/filepath"
	"testing"

	"github.com/MarekBleschke/dola/packages/database"
)

func TestAContextCarriesItsTransaction(t *testing.T) {
	db, _ := open(t, library(t, schema, baseline, addLoans), filepath.Join(t.TempDir(), "library.db"))
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	if got, ok := database.TxFrom(t.Context()); ok {
		t.Errorf("TxFrom = %v from a context without a transaction", got)
	}
	if got, ok := database.TxFrom(database.WithTx(t.Context(), tx)); !ok || got != tx {
		t.Errorf("TxFrom = %v, %v, want the transaction it was given", got, ok)
	}
}
