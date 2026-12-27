package store

import (
	"context"
	"database/sql"

	platform "github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
	"github.com/MarekBleschke/dola/packages/database"
)

// Transactions runs a use case's work in one SQLite transaction. The
// transaction travels in the work's context, and every meal prep store joins
// it, reading and writing through it, so the work is stored whole or not at
// all. The context carries it as database.WithTx does, so other modules'
// stores join it too.
type Transactions struct {
	db *sql.DB
}

// NewTransactions returns the transactions over db.
func NewTransactions(db *sql.DB) *Transactions {
	return &Transactions{db: db}
}

// InTransaction runs work in a transaction, committing it when work succeeds
// and rolling it back otherwise. Inside a transaction already, work joins it.
func (t *Transactions) InTransaction(ctx context.Context, work func(ctx context.Context) error) error {
	return platform.InTransaction(ctx, t.db, work)
}

// conn is what to query through: the transaction in ctx, or else db.
type conn interface {
	queryer
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// connection returns the transaction ctx carries, or db when it carries none.
func connection(ctx context.Context, db *sql.DB) conn {
	if tx, ok := database.TxFrom(ctx); ok {
		return tx
	}
	return db
}

// inTransaction runs a store's work in a transaction as InTransaction does:
// one of its own, or the one ctx carries, which then commits or rolls back as
// a whole.
func inTransaction(ctx context.Context, db *sql.DB, work func(*sql.Tx) error) error {
	return platform.InTransaction(ctx, db, func(ctx context.Context) error {
		tx, _ := database.TxFrom(ctx)
		return work(tx)
	})
}

// inReadTransaction runs work that only reads in a transaction, so that it sees a
// single version of what it reads. It joins the one ctx carries, as inTransaction
// does, but one of its own leaves the write lock to others.
func inReadTransaction(ctx context.Context, db *sql.DB, work func(*sql.Tx) error) error {
	if tx, joined := database.TxFrom(ctx); joined {
		return work(tx)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}
