package database

import (
	"context"
	"database/sql"

	"github.com/MarekBleschke/dola/packages/database"
)

// Transactions runs a use case's work in one SQLite transaction. The transaction
// travels in the work's context, and every store joins it through Connection, so the
// work is stored whole or not at all, whichever modules take part.
type Transactions struct {
	db *sql.DB
}

// NewTransactions returns the transactions over db.
func NewTransactions(db *sql.DB) *Transactions {
	return &Transactions{db: db}
}

// InTransaction runs work in a transaction, committing it when work succeeds and
// rolling it back otherwise. Inside a transaction already, work joins it.
func (t *Transactions) InTransaction(ctx context.Context, work func(ctx context.Context) error) error {
	if _, joined := database.TxFrom(ctx); joined {
		return work(ctx)
	}
	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := work(database.WithTx(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// Conn is what a store queries through.
type Conn interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Connection returns the transaction ctx carries, or db when it carries none. Every
// query of a store goes through it. Mera has one connection, and an open transaction
// holds it, so a query on db inside one would wait for itself forever.
func Connection(ctx context.Context, db *sql.DB) Conn {
	if tx, ok := database.TxFrom(ctx); ok {
		return tx
	}
	return db
}
