// Package app holds the use cases of Budżet, Salda and finishing a month, and the ports
// they need. A change loads what the ledger holds, lets the domain check it, and stores
// the result, all in one transaction.
package app

import (
	"context"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

// UnitOfWork runs work in one transaction of the database, which every store joins through
// work's context. Work inside one already becomes part of it. It has nothing to do with the
// transactions of Salda's items.
type UnitOfWork interface {
	InTransaction(ctx context.Context, work func(ctx context.Context) error) error
}

// Store is the storage port of the ledger. The use cases share it, because Budżet, Salda
// and finished months limit each other's changes.
type Store interface {
	BudgetStore
	SaldaStore
	MonthStore
}

// BudgetStore keeps Budżet.
type BudgetStore interface {
	// BudgetEntries returns every entry in their order, with its rules and destinations.
	BudgetEntries(ctx context.Context) (domain.BudgetEntries, error)
	// EntryAmounts returns a month's amounts by entry ID.
	EntryAmounts(ctx context.Context, month string) (map[string]domain.EntryAmounts, error)
	// HasAmountsAfter reports whether a month after month has a planned or recorded amount.
	HasAmountsAfter(ctx context.Context, entryID, month string) (bool, error)
	// RecordedMonths returns the months that have a recorded amount for an entry, in order.
	RecordedMonths(ctx context.Context, entryID string) ([]string, error)
	// AddEntry puts an entry after every other one, whatever its Position.
	AddEntry(ctx context.Context, entry domain.BudgetEntry) error
	// SaveRule sets the rule that starts in its month.
	SaveRule(ctx context.Context, entryID string, rule domain.DatedRule) error
	RetireEntry(ctx context.Context, entryID, month string) error
	// ClearAmounts removes what is planned and recorded for an entry in a month.
	ClearAmounts(ctx context.Context, entryID, month string) error
	SaveOverride(ctx context.Context, entryID, month string, amountGrosz *int64) error
	// SaveRecorded records an amount, or clears it. first says where it goes when the month
	// had none recorded.
	SaveRecorded(ctx context.Context, entryID, month string, amountGrosz *int64, first domain.Recording) error
	// DescribeRecorded sets the day and the description of what an entry contributed in a month.
	DescribeRecorded(ctx context.Context, entryID, month, day, description string) error
	// SaveDestination sets the destination that starts in its month.
	SaveDestination(ctx context.Context, entryID string, destination domain.DatedDestination) error
	// MoveRecorded changes where a recorded amount went.
	MoveRecorded(ctx context.Context, entryID, month string, itemID *string) error
	RenameEntry(ctx context.Context, entryID, name string) error
	SetEntryPlaces(ctx context.Context, places []domain.Place) error
}

// SaldaStore keeps Salda.
type SaldaStore interface {
	// SaldaItems returns every item in their order.
	SaldaItems(ctx context.Context) (domain.SaldaItems, error)
	HoldingPeriods(ctx context.Context) (domain.HoldingPeriods, error)
	// ItemsIn returns the items active in a month in their order, as they are in it.
	ItemsIn(ctx context.Context, month string) ([]domain.Item, error)
	// HasOnlyExcelTotals reports whether a month has only the totals of the Excel history. It
	// does until something is recorded in it, and again once that is gone.
	HasOnlyExcelTotals(ctx context.Context, month string) (bool, error)
	// Transactions returns every transaction of every item: the contributions from Budżet,
	// and then the others in the order they were added.
	Transactions(ctx context.Context) (domain.Transactions, error)
	// FormerNotes returns a month's notes from before balances were sums, by item ID.
	FormerNotes(ctx context.Context, month string) (map[string]string, error)
	// CheckedBalances returns the balances that the owner last set for a month, by item ID.
	CheckedBalances(ctx context.Context, month string) (map[string]int64, error)
	SaveCheckedBalance(ctx context.Context, itemID, month string, balanceGrosz int64) error
	// AddItem puts an item after every other one, whatever its Position.
	AddItem(ctx context.Context, item domain.SaldaItem) error
	// SaveHoldings sets what backs a skarbonka from a month on.
	SaveHoldings(ctx context.Context, skarbonkaID, month string, holdingIDs []string) error
	RetireItem(ctx context.Context, itemID, month string) error
	// SaveTransaction puts a new transaction after every other one. One that has its ID gets
	// the day, amount and description, and keeps its place. It never takes a contribution.
	// Both transactions of a pair are saved, or deleted, in one transaction of the store.
	SaveTransaction(ctx context.Context, made domain.Transaction) error
	DeleteTransaction(ctx context.Context, id string) error
	RenameItem(ctx context.Context, itemID, name string) error
	SaveTarget(ctx context.Context, skarbonkaID string, target domain.Target) error
	SetItemPlaces(ctx context.Context, places []domain.Place) error
}

// MonthStore keeps which months are finished.
type MonthStore interface {
	FinishedMonths(ctx context.Context) (domain.FinishedMonths, error)
	FinishMonth(ctx context.Context, month string) error
	ReopenMonth(ctx context.Context, month string) error
}
