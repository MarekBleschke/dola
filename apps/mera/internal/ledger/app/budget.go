package app

import (
	"context"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

// Budget holds the use cases of Budżet.
type Budget struct {
	store Store
	unit  UnitOfWork
	bills Bills
	now   func() time.Time
}

// Bills is the port to Opłaty, which another module keeps.
type Bills interface {
	// AmountDue returns what all the opłaty charge in a month.
	AmountDue(ctx context.Context, month string) (int64, error)
}

// NewBudget returns the use cases of Budżet over store. now gives a contribution its day.
func NewBudget(store Store, unit UnitOfWork, bills Bills, now func() time.Time) *Budget {
	return &Budget{store: store, unit: unit, bills: bills, now: now}
}

// Month returns a month's budget.
func (b *Budget) Month(ctx context.Context, month string) (budget domain.Budget, err error) {
	if err := domain.CheckMonth(month); err != nil {
		return domain.Budget{}, err
	}
	err = b.unit.InTransaction(ctx, func(ctx context.Context) error {
		entries, err := b.store.BudgetEntries(ctx)
		if err != nil {
			return err
		}
		amounts, err := b.store.EntryAmounts(ctx, month)
		if err != nil {
			return err
		}
		finished, err := b.store.FinishedMonths(ctx)
		if err != nil {
			return err
		}
		if !finished.Has(month) {
			due, err := b.bills.AmountDue(ctx, month)
			if err != nil {
				return err
			}
			amounts = domain.WithAmountDue(amounts, due)
		}
		items, err := b.store.SaldaItems(ctx)
		if err != nil {
			return err
		}
		budget = domain.PlanBudget(month, entries.In(month, amounts, items))
		return nil
	})
	return budget, err
}

// Add adds an entry from a month on, after the others, with its destination if it has one. Adding the same one again does nothing.
func (b *Budget) Add(ctx context.Context, month string, entry domain.Entry) error {
	entry, err := domain.NewEntry(entry.ID, entry.Name, entry.Direction, entry.Rule, entry.Destination)
	if err != nil {
		return err
	}
	return b.change(ctx, month, func(ctx context.Context, entries domain.BudgetEntries, finished domain.FinishedMonths) error {
		items, err := b.store.SaldaItems(ctx)
		if err != nil {
			return err
		}
		added, err := entries.Add(month, entry, items, finished)
		if err != nil || added == nil {
			return err
		}
		return b.store.AddEntry(ctx, *added)
	})
}

// ChangeRule sets an entry's rule from a month on.
func (b *Budget) ChangeRule(ctx context.Context, month, entryID string, rule domain.Rule) error {
	return b.change(ctx, month, func(ctx context.Context, entries domain.BudgetEntries, finished domain.FinishedMonths) error {
		if err := entries.ChangeRule(entryID, month, rule, finished); err != nil {
			return err
		}
		return b.store.SaveRule(ctx, entryID, domain.DatedRule{From: month, Rule: rule})
	})
}

// Retire removes an entry from a month on, with that month's amounts.
func (b *Budget) Retire(ctx context.Context, month, entryID string) error {
	return b.change(ctx, month, func(ctx context.Context, entries domain.BudgetEntries, finished domain.FinishedMonths) error {
		amountsAfter, err := b.store.HasAmountsAfter(ctx, entryID, month)
		if err != nil {
			return err
		}
		if err := entries.Retire(entryID, month, amountsAfter, finished); err != nil {
			return err
		}
		amounts, err := b.store.EntryAmounts(ctx, month)
		if err != nil {
			return err
		}
		if err := b.checkContributions(ctx, month, finished, entries.Contribution(entryID, month, nil, amounts)); err != nil {
			return err
		}
		if err := b.store.RetireEntry(ctx, entryID, month); err != nil {
			return err
		}
		return b.store.ClearAmounts(ctx, entryID, month)
	})
}

// Override sets an entry's planned amount for one month. No amount restores its default.
func (b *Budget) Override(ctx context.Context, month, entryID string, amountGrosz *int64) error {
	return b.change(ctx, month, func(ctx context.Context, entries domain.BudgetEntries, finished domain.FinishedMonths) error {
		if err := entries.CheckOverride(entryID, month, finished); err != nil {
			return err
		}
		return b.store.SaveOverride(ctx, entryID, month, amountGrosz)
	})
}

// Record sets or clears an entry's recorded amount.
func (b *Budget) Record(ctx context.Context, month, entryID string, amountGrosz *int64) error {
	return b.change(ctx, month, func(ctx context.Context, entries domain.BudgetEntries, finished domain.FinishedMonths) error {
		amounts, err := b.store.EntryAmounts(ctx, month)
		if err != nil {
			return err
		}
		if err := entries.CheckRecording(entryID, month, amounts, finished); err != nil {
			return err
		}
		if err := b.checkContributions(ctx, month, finished, entries.Contribution(entryID, month, amountGrosz, amounts)); err != nil {
			return err
		}
		return b.store.SaveRecorded(ctx, entryID, month, amountGrosz, entries.Recording(entryID, month, b.now()))
	})
}

// ConfirmSuggestions records suggested amounts, all of them or none.
func (b *Budget) ConfirmSuggestions(ctx context.Context, month string, confirmed []domain.ConfirmedAmount) error {
	return b.change(ctx, month, func(ctx context.Context, entries domain.BudgetEntries, finished domain.FinishedMonths) error {
		amounts, err := b.store.EntryAmounts(ctx, month)
		if err != nil {
			return err
		}
		if err := entries.CheckConfirmed(month, confirmed, amounts, finished); err != nil {
			return err
		}
		changes := make([]domain.ContributionChange, 0, len(confirmed))
		for _, suggestion := range confirmed {
			changes = append(changes, entries.Contribution(suggestion.EntryID, month, &suggestion.AmountGrosz, amounts))
		}
		if err := b.checkContributions(ctx, month, finished, changes...); err != nil {
			return err
		}
		for _, suggestion := range confirmed {
			if err := b.store.SaveRecorded(ctx, suggestion.EntryID, month, &suggestion.AmountGrosz, entries.Recording(suggestion.EntryID, month, b.now())); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetDestination sets the Salda item that an entry's amounts go to from a month on, or none.
// It also moves what that month has recorded.
func (b *Budget) SetDestination(ctx context.Context, month, entryID string, itemID *string) error {
	return b.change(ctx, month, func(ctx context.Context, entries domain.BudgetEntries, finished domain.FinishedMonths) error {
		items, err := b.store.SaldaItems(ctx)
		if err != nil {
			return err
		}
		if err := entries.CheckDestination(entryID, month, itemID, items, finished); err != nil {
			return err
		}
		recordedMonths, err := b.store.RecordedMonths(ctx, entryID)
		if err != nil {
			return err
		}
		if err := entries.CheckFinishedDestinations(entryID, month, itemID, recordedMonths, finished); err != nil {
			return err
		}
		amounts, err := b.store.EntryAmounts(ctx, month)
		if err != nil {
			return err
		}
		if err := entries.CheckMoving(entryID, month, itemID, amounts, finished); err != nil {
			return err
		}
		recorded := amounts[entryID].RecordedAmountGrosz
		if err := b.checkContributions(ctx, month, finished, domain.ContributionChange{EntryID: entryID, AmountGrosz: recorded, ItemID: itemID}); err != nil {
			return err
		}
		if err := b.store.SaveDestination(ctx, entryID, domain.DatedDestination{From: month, ItemID: itemID}); err != nil || recorded == nil {
			return err
		}
		return b.store.MoveRecorded(ctx, entryID, month, itemID)
	})
}

// Rename renames an entry in every month.
func (b *Budget) Rename(ctx context.Context, entryID, name string) error {
	return b.changeAlways(ctx, func(ctx context.Context, entries domain.BudgetEntries) error {
		name, err := entries.Rename(entryID, name)
		if err != nil {
			return err
		}
		return b.store.RenameEntry(ctx, entryID, name)
	})
}

// Reorder puts the listed entries in the order of ids, within the places they hold.
func (b *Budget) Reorder(ctx context.Context, ids []string) error {
	return b.changeAlways(ctx, func(ctx context.Context, entries domain.BudgetEntries) error {
		places, err := entries.Reorder(ids)
		if err != nil {
			return err
		}
		return b.store.SetEntryPlaces(ctx, places)
	})
}

// checkContributions refuses amounts to record in a month that the items they go to can't
// take, or can't do without.
func (b *Budget) checkContributions(ctx context.Context, month string, finished domain.FinishedMonths, changes ...domain.ContributionChange) error {
	items, err := b.store.SaldaItems(ctx)
	if err != nil {
		return err
	}
	transactions, err := b.store.Transactions(ctx)
	if err != nil {
		return err
	}
	return domain.Book{Items: items, Transactions: transactions, Finished: finished}.CheckContributions(month, changes)
}

// change runs work on the entries and the finished months in the transaction they were
// read in.
func (b *Budget) change(ctx context.Context, month string, work func(ctx context.Context, entries domain.BudgetEntries, finished domain.FinishedMonths) error) error {
	if err := domain.CheckMonth(month); err != nil {
		return err
	}
	return b.changeAlways(ctx, func(ctx context.Context, entries domain.BudgetEntries) error {
		finished, err := b.store.FinishedMonths(ctx)
		if err != nil {
			return err
		}
		return work(ctx, entries, finished)
	})
}

// changeAlways is change for what applies in every month, finished ones included.
func (b *Budget) changeAlways(ctx context.Context, work func(ctx context.Context, entries domain.BudgetEntries) error) error {
	return b.unit.InTransaction(ctx, func(ctx context.Context) error {
		entries, err := b.store.BudgetEntries(ctx)
		if err != nil {
			return err
		}
		return work(ctx, entries)
	})
}
