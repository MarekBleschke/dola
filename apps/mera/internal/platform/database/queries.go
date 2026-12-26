package database

import (
	"context"
	"database/sql"
	"fmt"
)

// QueryAll runs a query and reads each of its rows with scan. what names the rows in
// errors. It joins the transaction ctx carries.
func QueryAll[T any](ctx context.Context, db *sql.DB, what string, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := Connection(ctx, db).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	var found []T
	for rows.Next() {
		row, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", what, err)
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing %s: %w", what, err)
	}
	return found, nil
}

// Exec runs a statement. doing says what it does, in errors. It joins the transaction
// ctx carries.
func Exec(ctx context.Context, db *sql.DB, doing, statement string, args ...any) error {
	if _, err := Connection(ctx, db).ExecContext(ctx, statement, args...); err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	return nil
}

// SetPlaces moves rows to their places, all at once or not at all. statement takes a
// position, an ID and then args. A place is any struct of an ID and a position, such as
// a module's own Place.
func SetPlaces[P ~struct {
	ID       string
	Position int64
}](ctx context.Context, db *sql.DB, places []P, doing, statement string, args ...any) error {
	return NewTransactions(db).InTransaction(ctx, func(ctx context.Context) error {
		for _, place := range places {
			p := struct {
				ID       string
				Position int64
			}(place)
			if err := Exec(ctx, db, doing, statement, append([]any{p.Position, p.ID}, args...)...); err != nil {
				return err
			}
		}
		return nil
	})
}
