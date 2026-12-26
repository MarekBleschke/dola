package app

import (
	"context"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

// Months holds the use cases of finishing and reopening a month.
type Months struct {
	store  Store
	unit   UnitOfWork
	budget *Budget
	salda  *Salda
}

// NewMonths returns the use cases of finishing a month of budget and salda over store.
func NewMonths(store Store, unit UnitOfWork, budget *Budget, salda *Salda) *Months {
	return &Months{store: store, unit: unit, budget: budget, salda: salda}
}

// Finished reports whether a month is finished.
func (m *Months) Finished(ctx context.Context, month string) (bool, error) {
	if err := domain.CheckMonth(month); err != nil {
		return false, err
	}
	finished, err := m.store.FinishedMonths(ctx)
	return finished.Has(month), err
}

// Finish finishes a month if nothing keeps it from it, and returns what does otherwise.
// review is what the owner has already accepted.
func (m *Months) Finish(ctx context.Context, month string, review domain.Review) (completion domain.Completion, err error) {
	err = m.change(ctx, month, true, func(ctx context.Context) error {
		budget, err := m.budget.Month(ctx, month)
		if err != nil {
			return err
		}
		snapshot, err := m.salda.Snapshot(ctx, month)
		if err != nil {
			return err
		}
		finished, err := m.store.FinishedMonths(ctx)
		if err != nil {
			return err
		}
		if completion = domain.CheckCompletion(budget, snapshot, finished, review); !completion.Ready() {
			return nil
		}
		// Opłaty keeps no history, so the month keeps the plan it is finished with.
		if plan := budget.BillsPlannedAmount(); plan != nil {
			if err := m.store.SaveOverride(ctx, domain.BillsEntryID, month, plan); err != nil {
				return err
			}
		}
		return m.store.FinishMonth(ctx, month)
	})
	return completion, err
}

// Reopen opens a finished month for corrections if no later one is finished, and returns
// which one is otherwise.
func (m *Months) Reopen(ctx context.Context, month string) (completion domain.Completion, err error) {
	err = m.change(ctx, month, false, func(ctx context.Context) error {
		finished, err := m.store.FinishedMonths(ctx)
		if err != nil {
			return err
		}
		if completion = domain.CheckReopening(month, finished); !completion.Ready() {
			return nil
		}
		if err := m.store.SaveOverride(ctx, domain.BillsEntryID, month, nil); err != nil {
			return err
		}
		return m.store.ReopenMonth(ctx, month)
	})
	return completion, err
}

// change runs work in a transaction, unless the month is already finished or open as wanted.
func (m *Months) change(ctx context.Context, month string, finished bool, work func(ctx context.Context) error) error {
	if _, err := domain.ParseMonth(month); err != nil {
		return err
	}
	return m.unit.InTransaction(ctx, func(ctx context.Context) error {
		if now, err := m.Finished(ctx, month); err != nil || now == finished {
			return err
		}
		return work(ctx)
	})
}
