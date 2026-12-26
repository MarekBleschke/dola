package domain

import (
	"slices"
	"strings"
	"time"
)

const (
	ErrSnapshotMonth     Invalid = "Invalid snapshot month"
	ErrItem              Invalid = "Invalid snapshot item"
	ErrHoldings          Invalid = "Choose distinct accounts or term deposits"
	ErrLiabilityNegative Invalid = "Enter the outstanding liability as a positive amount or zero"
)

// maxAmountGrosz is the largest amount that can be saved.
const maxAmountGrosz = 999_999_999_999

// ItemKind says what a Salda item is.
type ItemKind string

const (
	Account    ItemKind = "account"
	Deposit    ItemKind = "deposit"
	Skarbonka  ItemKind = "fund"
	Cash       ItemKind = "cash"
	Asset      ItemKind = "asset"
	Investment ItemKind = "investment"
	Liability  ItemKind = "liability"
)

// CheckAmount refuses a balance that an item of this kind can't have.
func (k ItemKind) CheckAmount(amountGrosz int64) error {
	if k == Liability && amountGrosz < 0 {
		return ErrLiabilityNegative
	}
	return nil
}

// isCompared reports whether the owner has something to compare the balance of an item of
// this kind with, such as the bank. A skarbonka is the owner's own division of accounts,
// and the value of a fixed asset is an estimate.
func (k ItemKind) isCompared() bool { return k != Skarbonka && k != Asset }

// NewItem is a Salda item to add.
type NewItem struct {
	Name       string
	Kind       ItemKind
	ActiveFrom string
	// A skarbonka names the accounts and deposits that back it as HoldingIDs, or its
	// only account as AccountID.
	AccountID  *string
	HoldingIDs []string
	// Target is only for a skarbonka.
	Target Target
	// BalanceGrosz is what the item starts with, as its opening transaction.
	BalanceGrosz int64
}

// Opening returns the opening transaction of an item to add, on the first day it is there.
func (n NewItem) Opening(id, itemID string) Transaction {
	return Transaction{ID: id, ItemID: itemID, Day: n.ActiveFrom + "-01", AmountGrosz: n.BalanceGrosz, IsOpening: true}
}

// Checked returns the item with its name and note trimmed and its holdings in order, or
// refuses it.
func (n NewItem) Checked() (NewItem, error) {
	n.Name = strings.TrimSpace(n.Name)
	if n.Name == "" || !hasYear(n.ActiveFrom) ||
		(n.AccountID != nil || len(n.HoldingIDs) > 0) && n.Kind != Skarbonka ||
		n.AccountID != nil && len(n.HoldingIDs) > 0 {
		return NewItem{}, ErrItem
	}
	if len(n.HoldingIDs) > 0 {
		holdings, err := CheckHoldings(n.HoldingIDs)
		if err != nil {
			return NewItem{}, err
		}
		n.HoldingIDs = holdings
	}
	target, err := n.Target.checked()
	if err != nil {
		return NewItem{}, err
	}
	if n.Kind != Skarbonka && !target.equals(Target{}) {
		return NewItem{}, ErrTargetKind
	}
	n.Target = target
	return n, n.Kind.CheckAmount(n.BalanceGrosz)
}

// CheckHoldings returns what backs a skarbonka in the order it is stored in, or
// refuses it.
func CheckHoldings(ids []string) ([]string, error) {
	ordered := slices.Sorted(slices.Values(ids))
	if len(ordered) == 0 || slices.Contains(ordered, "") || len(slices.Compact(ordered)) != len(ids) {
		return nil, ErrHoldings
	}
	return ordered, nil
}

// Item is something the household owns or owes, as it stands in one month.
type Item struct {
	ID   string
	Name string
	Kind ItemKind
	// HoldingIDs are the accounts and deposits that back a skarbonka in the month.
	HoldingIDs []string
	// Target is the skarbonka's in every month.
	Target Target
}

// SnapshotEntry is an item with its balance at the end of the month.
type SnapshotEntry struct {
	Item
	// AmountGrosz is nil before the item's opening transaction, and in a month that has only
	// Excel totals.
	AmountGrosz *int64
	// StartGrosz is the balance at the end of the month before, if there was one.
	StartGrosz *int64
	// Transactions are the month's, by day.
	Transactions Transactions
	// FormerNote is a note about the balance from before it was a sum of transactions.
	FormerNote string
	// IsChecked says that the owner set the balance in an open month and that it is still the
	// same.
	IsChecked bool
	// SuggestedContributionGrosz is how much to add to a skarbonka with a target amount and a
	// target month in an open month. It is nil while it has no balance.
	SuggestedContributionGrosz *int64
	// TargetStatus is empty in a finished month.
	TargetStatus TargetStatus
}

// Snapshot is Salda at the end of one month.
type Snapshot struct {
	Month   string
	Date    string // the last day of the month, as YYYY-MM-DD
	Entries []SnapshotEntry
	// NetWorthGrosz is a subtotal when the snapshot isn't complete.
	NetWorthGrosz  int64
	MissingItemIDs []string
	Complete       bool
	// OnlyExcelTotals says that the Excel history has totals for the month and nothing else.
	OnlyExcelTotals bool
	// Coverage is nil when nothing backs a skarbonka.
	Coverage *Coverage
}

// SnapshotRecords is what is stored about the balances of a month.
type SnapshotRecords struct {
	// Items are the ones active in the month, in their order.
	Items []Item
	// Transactions are the ones through the month, or more.
	Transactions    Transactions
	IsFinished      bool
	OnlyExcelTotals bool
	// FormerNotes are by item ID.
	FormerNotes map[string]string
	// CheckedGrosz are the balances that the owner last set for the month, by item ID.
	CheckedGrosz map[string]int64
}

// NewSnapshot works out the balances of a month and what follows from them. Only an open
// month gets checked balances, suggested contributions and target statuses.
func NewSnapshot(month time.Time, records SnapshotRecords) Snapshot {
	snapshot := Snapshot{
		Month:           month.Format("2006-01"),
		Date:            month.AddDate(0, 1, -1).Format(time.DateOnly),
		OnlyExcelTotals: records.OnlyExcelTotals,
	}
	previous := monthBefore(snapshot.Month)
	for _, item := range records.Items {
		entry := SnapshotEntry{Item: item, FormerNote: records.FormerNotes[item.ID]}
		if !records.OnlyExcelTotals {
			transactions := records.Transactions.of(item.ID)
			entry.AmountGrosz, entry.StartGrosz = transactions.balance(snapshot.Month), transactions.balance(previous)
			entry.Transactions = transactions.in(snapshot.Month)
		}
		if !records.IsFinished {
			checked, wasChecked := records.CheckedGrosz[item.ID]
			entry.IsChecked = wasChecked && entry.AmountGrosz != nil && *entry.AmountGrosz == checked
			entry.SuggestedContributionGrosz = entry.suggestContribution(snapshot.Month)
			entry.TargetStatus = entry.targetStatus(snapshot.Month)
		}
		snapshot.Entries = append(snapshot.Entries, entry)
	}
	snapshot.summarize()
	snapshot.Coverage = cover(snapshot.Entries)
	return snapshot
}

// unchecked returns the balances to compare that the owner didn't check in the month.
func (s Snapshot) unchecked() []UncheckedBalance {
	var unchecked []UncheckedBalance
	for _, entry := range s.Entries {
		if entry.Kind.isCompared() && !entry.IsChecked {
			unchecked = append(unchecked, UncheckedBalance{entry.ID, entry.Name})
		}
	}
	return unchecked
}

// summarize works out net worth and what is missing from it. A backed skarbonka doesn't
// count in it, as its holdings do already.
func (s *Snapshot) summarize() {
	for _, entry := range s.Entries {
		switch {
		case entry.AmountGrosz == nil:
			s.MissingItemIDs = append(s.MissingItemIDs, entry.ID)
		case entry.Kind == Liability:
			s.NetWorthGrosz -= *entry.AmountGrosz
		case len(entry.HoldingIDs) == 0:
			s.NetWorthGrosz += *entry.AmountGrosz
		}
	}
	s.Complete = len(s.MissingItemIDs) == 0 && !s.OnlyExcelTotals
}
