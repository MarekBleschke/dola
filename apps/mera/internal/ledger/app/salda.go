package app

import (
	"context"
	"crypto/rand"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

// Salda holds the use cases of Salda.
type Salda struct {
	store Store
	unit  UnitOfWork
}

// NewSalda returns the use cases of Salda over store.
func NewSalda(store Store, unit UnitOfWork) *Salda {
	return &Salda{store: store, unit: unit}
}

// Snapshot returns a month's snapshot.
func (s *Salda) Snapshot(ctx context.Context, month string) (snapshot domain.Snapshot, err error) {
	first, err := domain.ParseMonth(month)
	if err != nil {
		return domain.Snapshot{}, err
	}
	err = s.unit.InTransaction(ctx, func(ctx context.Context) error {
		records, err := s.records(ctx, month)
		if err != nil {
			return err
		}
		snapshot = domain.NewSnapshot(first, records)
		return nil
	})
	return snapshot, err
}

func (s *Salda) records(ctx context.Context, month string) (records domain.SnapshotRecords, err error) {
	if records.Items, err = s.store.ItemsIn(ctx, month); err != nil {
		return records, err
	}
	if records.Transactions, err = s.store.Transactions(ctx); err != nil {
		return records, err
	}
	if records.OnlyExcelTotals, err = s.store.HasOnlyExcelTotals(ctx, month); err != nil {
		return records, err
	}
	if records.FormerNotes, err = s.store.FormerNotes(ctx, month); err != nil {
		return records, err
	}
	if records.CheckedGrosz, err = s.store.CheckedBalances(ctx, month); err != nil {
		return records, err
	}
	finished, err := s.store.FinishedMonths(ctx)
	records.IsFinished = finished.Has(month)
	return records, err
}

// Add adds an item after the others, with its opening transaction. Adding the same one
// again does nothing.
func (s *Salda) Add(ctx context.Context, id string, item domain.NewItem) error {
	item, err := item.Checked()
	if err != nil {
		return err
	}
	return s.change(ctx, func(ctx context.Context, items domain.SaldaItems, finished domain.FinishedMonths) error {
		periods, err := s.store.HoldingPeriods(ctx)
		if err != nil {
			return err
		}
		added, err := items.Add(id, item, periods, finished)
		if err != nil || added == nil {
			return err
		}
		if err := s.store.AddItem(ctx, *added); err != nil {
			return err
		}
		if err := s.store.SaveTransaction(ctx, item.Opening(rand.Text(), id)); err != nil || len(item.HoldingIDs) == 0 {
			return err
		}
		return s.store.SaveHoldings(ctx, id, item.ActiveFrom, item.HoldingIDs)
	})
}

// Retire removes an item from a month on.
func (s *Salda) Retire(ctx context.Context, id, month string) error {
	if domain.CheckMonth(month) != nil {
		return domain.ErrSnapshotMonth
	}
	return s.change(ctx, func(ctx context.Context, items domain.SaldaItems, finished domain.FinishedMonths) error {
		transactions, err := s.store.Transactions(ctx)
		if err != nil {
			return err
		}
		periods, err := s.store.HoldingPeriods(ctx)
		if err != nil {
			return err
		}
		entries, err := s.store.BudgetEntries(ctx)
		if err != nil {
			return err
		}
		unusedOpening, err := items.Retire(id, month, transactions, periods, entries, finished)
		if err != nil {
			return err
		}
		if unusedOpening != nil {
			if err := s.store.DeleteTransaction(ctx, *unusedOpening); err != nil {
				return err
			}
		}
		return s.store.RetireItem(ctx, id, month)
	})
}

// SetHoldings sets the accounts and term deposits that back a skarbonka from a month on.
func (s *Salda) SetHoldings(ctx context.Context, id, month string, holdingIDs []string) error {
	if err := domain.CheckMonth(month); err != nil {
		return err
	}
	holdingIDs, err := domain.CheckHoldings(holdingIDs)
	if err != nil {
		return err
	}
	return s.change(ctx, func(ctx context.Context, items domain.SaldaItems, finished domain.FinishedMonths) error {
		periods, err := s.store.HoldingPeriods(ctx)
		if err != nil {
			return err
		}
		changed, err := items.ChangeHoldings(id, month, holdingIDs, periods, finished)
		if err != nil || !changed {
			return err
		}
		return s.store.SaveHoldings(ctx, id, month, holdingIDs)
	})
}

// AddTransaction records a deposit to an item or a withdrawal from it, and with the item of a
// pair also the other transaction of it. Adding the same one again does nothing.
func (s *Salda) AddTransaction(ctx context.Context, transaction domain.Transaction) error {
	if transaction.Pair.ItemID != "" {
		transaction.Pair.ID = rand.Text()
	}
	return s.book(ctx, func(ctx context.Context, book domain.Book) error {
		added, err := book.Add(transaction)
		if err != nil {
			return err
		}
		return s.saveTransactions(ctx, added)
	})
}

// SetAmount makes an item's balance in a month the given one, and checked. The difference becomes a
// transaction with the ID, day and description of set, unless there is none.
func (s *Salda) SetAmount(ctx context.Context, month string, balanceGrosz int64, set domain.Transaction) error {
	return s.book(ctx, func(ctx context.Context, book domain.Book) error {
		added, err := book.SetAmount(month, balanceGrosz, set)
		if err != nil {
			return err
		}
		if err := s.store.SaveCheckedBalance(ctx, set.ItemID, month, balanceGrosz); err != nil || added == nil {
			return err
		}
		return s.store.SaveTransaction(ctx, *added)
	})
}

// EditTransaction changes only what edit holds in a transaction, and in the other one of its
// pair.
func (s *Salda) EditTransaction(ctx context.Context, itemID, id string, edit domain.TransactionEdit) error {
	return s.book(ctx, func(ctx context.Context, book domain.Book) error {
		edited, err := book.Edit(itemID, id, edit)
		if err != nil {
			return err
		}
		return s.saveTransactions(ctx, edited)
	})
}

// EditContribution changes only what edit holds in what an entry contributed to an item in
// a month. Its amount is the one that Budżet has recorded.
func (s *Salda) EditContribution(ctx context.Context, month, itemID, entryID string, edit domain.TransactionEdit) error {
	return s.book(ctx, func(ctx context.Context, book domain.Book) error {
		edited, err := book.EditContribution(month, itemID, entryID, edit)
		if err != nil {
			return err
		}
		entries, err := s.store.BudgetEntries(ctx)
		if err != nil {
			return err
		}
		amounts, err := s.store.EntryAmounts(ctx, month)
		if err != nil {
			return err
		}
		if recorded := amounts[entryID].RecordedAmountGrosz; recorded == nil || *recorded != edited.AmountGrosz {
			if err := entries.CheckRecording(entryID, month, amounts, book.Finished); err != nil {
				return err
			}
			if err := s.store.SaveRecorded(ctx, entryID, month, &edited.AmountGrosz, domain.Recording{ItemID: &itemID, Day: edited.Day}); err != nil {
				return err
			}
		}
		return s.store.DescribeRecorded(ctx, entryID, month, edited.Day, edited.Description)
	})
}

// DeleteTransaction removes a transaction, and the other one of its pair.
func (s *Salda) DeleteTransaction(ctx context.Context, itemID, id string) error {
	return s.book(ctx, func(ctx context.Context, book domain.Book) error {
		deleted, err := book.Delete(itemID, id)
		if err != nil {
			return err
		}
		for _, each := range deleted {
			if err := s.store.DeleteTransaction(ctx, each.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Salda) saveTransactions(ctx context.Context, made domain.Transactions) error {
	for _, each := range made {
		if err := s.store.SaveTransaction(ctx, each); err != nil {
			return err
		}
	}
	return nil
}

// book runs work on what a change of a transaction has to fit, in the transaction of the
// store that it was read in.
func (s *Salda) book(ctx context.Context, work func(ctx context.Context, book domain.Book) error) error {
	return s.change(ctx, func(ctx context.Context, items domain.SaldaItems, finished domain.FinishedMonths) error {
		transactions, err := s.store.Transactions(ctx)
		if err != nil {
			return err
		}
		periods, err := s.store.HoldingPeriods(ctx)
		if err != nil {
			return err
		}
		return work(ctx, domain.Book{Items: items, Holdings: periods, Transactions: transactions, Finished: finished})
	})
}

// Rename renames an item in every month.
func (s *Salda) Rename(ctx context.Context, id, name string) error {
	return s.change(ctx, func(ctx context.Context, items domain.SaldaItems, _ domain.FinishedMonths) error {
		name, err := items.Rename(id, name)
		if err != nil {
			return err
		}
		return s.store.RenameItem(ctx, id, name)
	})
}

// EditTarget changes only what edit holds in a skarbonka's target, in every month.
func (s *Salda) EditTarget(ctx context.Context, id string, edit domain.TargetEdit) error {
	return s.change(ctx, func(ctx context.Context, items domain.SaldaItems, _ domain.FinishedMonths) error {
		target, err := items.EditTarget(id, edit)
		if err != nil {
			return err
		}
		return s.store.SaveTarget(ctx, id, target)
	})
}

// Reorder puts the listed items in the order of ids, within the places they hold.
func (s *Salda) Reorder(ctx context.Context, ids []string) error {
	return s.change(ctx, func(ctx context.Context, items domain.SaldaItems, _ domain.FinishedMonths) error {
		places, err := items.Reorder(ids)
		if err != nil {
			return err
		}
		return s.store.SetItemPlaces(ctx, places)
	})
}

// change runs work on the items and the finished months in the transaction they were read in.
func (s *Salda) change(ctx context.Context, work func(ctx context.Context, items domain.SaldaItems, finished domain.FinishedMonths) error) error {
	return s.unit.InTransaction(ctx, func(ctx context.Context) error {
		items, err := s.store.SaldaItems(ctx)
		if err != nil {
			return err
		}
		finished, err := s.store.FinishedMonths(ctx)
		if err != nil {
			return err
		}
		return work(ctx, items, finished)
	})
}
