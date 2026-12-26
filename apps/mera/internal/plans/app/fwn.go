package app

import (
	"context"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
)

// FWNStore is the storage port for FWN.
type FWNStore interface {
	// FWNExpenses returns a year's expenses in their order.
	FWNExpenses(ctx context.Context, year int) (domain.FWNExpenses, error)
	// AddFWNExpense puts an expense after every other one in its year, whatever its Position.
	AddFWNExpense(ctx context.Context, year int, expense domain.FWNExpense) error
	// SaveFWNExpense overwrites the name and amount of an expense in its year.
	SaveFWNExpense(ctx context.Context, year int, expense domain.FWNExpense) error
	DeleteFWNExpense(ctx context.Context, year int, id string) error
	SetFWNPlaces(ctx context.Context, year int, places []domain.Place) error
}

// FWN holds the use cases of the annual FWN plans.
type FWN struct {
	store        FWNStore
	transactions Transactions
}

// NewFWN returns the FWN use cases over store.
func NewFWN(store FWNStore, transactions Transactions) *FWN {
	return &FWN{store: store, transactions: transactions}
}

// Plan returns a year's plan.
func (f *FWN) Plan(ctx context.Context, year int) (domain.FWNPlan, error) {
	expenses, err := f.store.FWNExpenses(ctx, year)
	if err != nil {
		return domain.FWNPlan{}, err
	}
	previous, err := f.store.FWNExpenses(ctx, year-1)
	if err != nil {
		return domain.FWNPlan{}, err
	}
	return domain.PlanFWN(year, expenses, previous), nil
}

// Add adds an expense to a year's plan, after its other expenses.
func (f *FWN) Add(ctx context.Context, year int, expense domain.FWNExpense) error {
	return f.change(ctx, year, func(ctx context.Context, expenses domain.FWNExpenses) error {
		added, err := expenses.Add(expense)
		if err != nil {
			return err
		}
		return f.store.AddFWNExpense(ctx, year, added)
	})
}

// Rename renames an expense in one year's plan.
func (f *FWN) Rename(ctx context.Context, year int, id, name string) error {
	return f.change(ctx, year, func(ctx context.Context, expenses domain.FWNExpenses) error {
		renamed, err := expenses.Rename(id, name)
		if err != nil {
			return err
		}
		return f.store.SaveFWNExpense(ctx, year, renamed)
	})
}

// SetAmount sets an expense's cost in one year's plan.
func (f *FWN) SetAmount(ctx context.Context, year int, id string, amountGrosz int64) error {
	return f.change(ctx, year, func(ctx context.Context, expenses domain.FWNExpenses) error {
		changed, err := expenses.SetAmount(id, amountGrosz)
		if err != nil {
			return err
		}
		return f.store.SaveFWNExpense(ctx, year, changed)
	})
}

// Delete deletes an expense from one year's plan.
func (f *FWN) Delete(ctx context.Context, year int, id string) error {
	return f.change(ctx, year, func(ctx context.Context, expenses domain.FWNExpenses) error {
		if _, err := expenses.Find(id); err != nil {
			return err
		}
		return f.store.DeleteFWNExpense(ctx, year, id)
	})
}

// Reorder puts a year's listed expenses in the order of ids, within the places they hold.
func (f *FWN) Reorder(ctx context.Context, year int, ids []string) error {
	return f.change(ctx, year, func(ctx context.Context, expenses domain.FWNExpenses) error {
		places, err := expenses.Reorder(ids)
		if err != nil {
			return err
		}
		return f.store.SetFWNPlaces(ctx, year, places)
	})
}

// CopyRecurring copies the source year's recurring expenses, in their order, after the
// target year's other expenses. The copies are expenses of their own.
func (f *FWN) CopyRecurring(ctx context.Context, source, target int) error {
	if source == target {
		return domain.ErrFWNCopySameYear
	}
	return f.change(ctx, target, func(ctx context.Context, expenses domain.FWNExpenses) error {
		from, err := f.store.FWNExpenses(ctx, source)
		if err != nil {
			return err
		}
		copies, err := expenses.CopyRecurringFrom(from)
		if err != nil {
			return err
		}
		for _, expense := range copies {
			if err := f.store.AddFWNExpense(ctx, target, expense); err != nil {
				return err
			}
		}
		return nil
	})
}

// change runs work on a year's expenses in the transaction they were read in.
func (f *FWN) change(ctx context.Context, year int, work func(ctx context.Context, expenses domain.FWNExpenses) error) error {
	return f.transactions.InTransaction(ctx, func(ctx context.Context) error {
		expenses, err := f.store.FWNExpenses(ctx, year)
		if err != nil {
			return err
		}
		return work(ctx, expenses)
	})
}
