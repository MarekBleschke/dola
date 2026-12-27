// Package requestkeystore keeps request keys in ziva's SQLite database.
package requestkeystore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
	"github.com/MarekBleschke/dola/packages/database"
)

// Store keeps request keys in platform_request_keys.
type Store struct {
	db *sql.DB
}

var _ requestkeys.Store = (*Store)(nil)

// New returns the request key store over db.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// InTransaction runs work in a transaction that its context carries as
// database.WithTx does, or joins the one ctx carries already.
func (s *Store) InTransaction(ctx context.Context, work func(ctx context.Context) error) error {
	if _, joined := database.TxFrom(ctx); joined {
		return work(ctx)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// A write that changes nothing takes the write lock before the first read. A
	// request with the same key then waits here until this one has saved its key.
	if _, err := tx.ExecContext(ctx, `DELETE FROM platform_request_keys WHERE 0`); err != nil {
		return err
	}
	if err := work(database.WithTx(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteBefore forgets the keys saved before the time.
func (s *Store) DeleteBefore(ctx context.Context, before time.Time) error {
	if _, err := s.conn(ctx).ExecContext(ctx, `DELETE FROM platform_request_keys WHERE created_at < ?`, stamp(before)); err != nil {
		return fmt.Errorf("deleting expired request keys: %w", err)
	}
	return nil
}

// Find returns what was saved under key.
func (s *Store) Find(ctx context.Context, key requestkeys.Key) (requestkeys.Saved, bool, error) {
	var saved requestkeys.Saved
	var made string
	err := s.conn(ctx).QueryRowContext(ctx, `SELECT operation, fingerprint, made FROM platform_request_keys WHERE key = ?`, string(key)).
		Scan(&saved.Operation, &saved.Fingerprint, &made)
	if errors.Is(err, sql.ErrNoRows) {
		return requestkeys.Saved{}, false, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(made), &saved.Made)
	}
	if err != nil {
		return requestkeys.Saved{}, false, fmt.Errorf("reading a request key: %w", err)
	}
	return saved, true, nil
}

// Save remembers a change under key.
func (s *Store) Save(ctx context.Context, key requestkeys.Key, saved requestkeys.Saved, at time.Time) error {
	made, err := json.Marshal(saved.Made)
	if err == nil {
		_, err = s.conn(ctx).ExecContext(ctx,
			`INSERT INTO platform_request_keys (key, operation, fingerprint, made, created_at) VALUES (?, ?, ?, ?, ?)`,
			string(key), saved.Operation, saved.Fingerprint, string(made), stamp(at))
	}
	if err != nil {
		return fmt.Errorf("saving a request key: %w", err)
	}
	return nil
}

// stamp writes a time so that later ones sort after earlier ones.
func stamp(at time.Time) string { return at.UTC().Format(time.RFC3339) }

type conn interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) conn(ctx context.Context) conn {
	if tx, ok := database.TxFrom(ctx); ok {
		return tx
	}
	return s.db
}
