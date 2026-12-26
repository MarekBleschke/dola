// Package saves keeps the receipts of saves, so that a client that lost an answer can
// find out whether its save was stored, and can repeat it without storing it twice.
package saves

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

// ErrReused means a save ID already belongs to a different change.
var ErrReused = errors.New("The save ID was already used for a different change")

// Receipts keeps a receipt of every save that had an ID.
type Receipts struct {
	db           *sql.DB
	transactions *database.Transactions
}

// NewReceipts returns the receipts in db.
func NewReceipts(db *sql.DB) *Receipts {
	return &Receipts{db: db, transactions: database.NewTransactions(db)}
}

// Applied reports whether the save with this ID was stored.
func (r *Receipts) Applied(ctx context.Context, id string) (applied bool, err error) {
	err = database.Connection(ctx, r.db).QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM platform_save_receipts WHERE id = ?)`, id).Scan(&applied)
	if err != nil {
		return false, fmt.Errorf("looking for a save receipt: %w", err)
	}
	return applied, nil
}

// record stores the receipt of a change, in the transaction ctx carries. repeated says
// that this same change already has it. It returns ErrReused if another change does.
func (r *Receipts) record(ctx context.Context, id, operation string, change any) (repeated bool, err error) {
	payload, err := json.Marshal(change)
	if err != nil {
		return false, fmt.Errorf("describing a save: %w", err)
	}
	fingerprint := sha256.Sum256(append([]byte(operation+"\n"), payload...))
	conn := database.Connection(ctx, r.db)
	var applied []byte
	err = conn.QueryRowContext(ctx, `SELECT fingerprint FROM platform_save_receipts WHERE id = ?`, id).Scan(&applied)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := conn.ExecContext(ctx, `INSERT INTO platform_save_receipts (id, fingerprint) VALUES (?, ?)`, id, fingerprint[:]); err != nil {
			return false, fmt.Errorf("storing a save receipt: %w", err)
		}
		return false, nil
	case err != nil:
		return false, fmt.Errorf("reading a save receipt: %w", err)
	case !bytes.Equal(applied, fingerprint[:]):
		return false, ErrReused
	default:
		return true, nil
	}
}
