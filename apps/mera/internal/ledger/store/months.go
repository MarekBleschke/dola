package store

import (
	"context"
	"database/sql"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

// FinishedMonths returns the finished months, first to last.
func (s *Store) FinishedMonths(ctx context.Context) (domain.FinishedMonths, error) {
	return database.QueryAll(ctx, s.db, "finished months", func(rows *sql.Rows) (month string, err error) {
		err = rows.Scan(&month)
		return month, err
	}, `SELECT month FROM ledger_finished_months ORDER BY month`)
}

// FinishMonth marks a month as finished.
func (s *Store) FinishMonth(ctx context.Context, month string) error {
	return database.Exec(ctx, s.db, "finishing a month", `INSERT INTO ledger_finished_months (month) VALUES (?)`, month)
}

// ReopenMonth marks a month as open.
func (s *Store) ReopenMonth(ctx context.Context, month string) error {
	return database.Exec(ctx, s.db, "reopening a month", `DELETE FROM ledger_finished_months WHERE month = ?`, month)
}
