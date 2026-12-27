package store

import (
	"context"
	"database/sql"

	"github.com/MarekBleschke/dola/packages/database"
)

// conn is what to read and write through: the transaction in ctx, or else db.
type conn interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// connection returns the transaction ctx carries, or db when it carries none.
func connection(ctx context.Context, db *sql.DB) conn {
	if tx, ok := database.TxFrom(ctx); ok {
		return tx
	}
	return db
}
