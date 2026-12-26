package store

import (
	"context"
	"database/sql"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
)

// FWN keeps the annual FWN plans.
type FWN struct {
	db *sql.DB
}

// NewFWN returns the FWN store over db.
func NewFWN(db *sql.DB) *FWN {
	return &FWN{db: db}
}

// FWNExpenses returns a year's expenses in their order.
func (s *FWN) FWNExpenses(ctx context.Context, year int) (domain.FWNExpenses, error) {
	return database.QueryAll(ctx, s.db, "FWN expenses", func(rows *sql.Rows) (expense domain.FWNExpense, err error) {
		err = rows.Scan(&expense.ID, &expense.Kind, &expense.Name, &expense.AmountGrosz, &expense.Position)
		return expense, err
	}, `SELECT id, kind, name, amount_grosz, position FROM plans_fwn_expenses WHERE year = ? ORDER BY position, rowid`, year)
}

// AddFWNExpense puts an expense after every other one in its year.
func (s *FWN) AddFWNExpense(ctx context.Context, year int, expense domain.FWNExpense) error {
	return database.Exec(ctx, s.db, "adding an FWN expense", `
		INSERT INTO plans_fwn_expenses (year, id, kind, name, amount_grosz, position)
		VALUES (?1, ?2, ?3, ?4, ?5, (SELECT COALESCE(MAX(position), 0) + 1 FROM plans_fwn_expenses WHERE year = ?1))`,
		year, expense.ID, expense.Kind, expense.Name, expense.AmountGrosz)
}

// SaveFWNExpense overwrites the name and amount of an expense in its year.
func (s *FWN) SaveFWNExpense(ctx context.Context, year int, expense domain.FWNExpense) error {
	return database.Exec(ctx, s.db, "saving an FWN expense",
		`UPDATE plans_fwn_expenses SET name = ?, amount_grosz = ? WHERE year = ? AND id = ?`,
		expense.Name, expense.AmountGrosz, year, expense.ID)
}

// DeleteFWNExpense deletes an expense from one year.
func (s *FWN) DeleteFWNExpense(ctx context.Context, year int, id string) error {
	return database.Exec(ctx, s.db, "deleting an FWN expense", `DELETE FROM plans_fwn_expenses WHERE year = ? AND id = ?`, year, id)
}

// SetFWNPlaces moves expenses of one year to their places.
func (s *FWN) SetFWNPlaces(ctx context.Context, year int, places []domain.Place) error {
	return database.SetPlaces(ctx, s.db, places, "ordering FWN expenses",
		`UPDATE plans_fwn_expenses SET position = ? WHERE id = ? AND year = ?`, year)
}
