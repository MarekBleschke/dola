package database

import (
	"context"
	"database/sql"

	"github.com/MarekBleschke/dola/packages/database"
)

// InTransaction runs work in a transaction that writes, committing it when work
// succeeds and rolling it back otherwise. Work's context carries the transaction
// as database.WithTx does, so every module's stores join it. Inside a transaction
// already, work joins that one.
func InTransaction(ctx context.Context, db *sql.DB, work func(ctx context.Context) error) error {
	if _, joined := database.TxFrom(ctx); joined {
		return work(ctx)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Work reads before it writes. A transaction that has read can't wait for
	// another writer to finish, so SQLite would refuse its first write. A write
	// that changes nothing takes the write lock first and waits instead, so two of
	// these transactions never run side by side.
	if _, err := tx.ExecContext(ctx, `DELETE FROM platform_schema WHERE 0`); err != nil {
		return err
	}
	if err := work(database.WithTx(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}
