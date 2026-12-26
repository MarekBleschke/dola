// Package store keeps the ledger in SQLite. Every query goes through
// database.Connection, so that it joins the transaction its context carries.
package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

// Store keeps Budżet, Salda and which months are finished.
type Store struct {
	db *sql.DB
}

// New returns the ledger's store over db. db may be nil when every call is inside a
// transaction.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// byID runs a query for an ID and a value, and returns the values by ID.
func byID[T any](ctx context.Context, db *sql.DB, what, query string, args ...any) (map[string]T, error) {
	values := map[string]T{}
	_, err := database.QueryAll(ctx, db, what, func(rows *sql.Rows) (struct{}, error) {
		var id string
		var value T
		err := rows.Scan(&id, &value)
		values[id] = value
		return struct{}{}, err
	}, query, args...)
	return values, err
}

// read reads a query's one row into targets. what names the row in errors.
func read(ctx context.Context, db *sql.DB, what string, targets []any, query string, args ...any) error {
	if err := database.Connection(ctx, db).QueryRowContext(ctx, query, args...).Scan(targets...); err != nil {
		return fmt.Errorf("reading %s: %w", what, err)
	}
	return nil
}

// atOnce runs work that needs several statements whole or not at all.
func atOnce(ctx context.Context, db *sql.DB, work func(ctx context.Context) error) error {
	return database.NewTransactions(db).InTransaction(ctx, work)
}
