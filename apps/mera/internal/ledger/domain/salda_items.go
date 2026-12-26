package domain

import (
	"cmp"
	"slices"
)

const (
	ErrItemRepeated Invalid = "Each item may appear only once"

	ErrItemUnknown  Conflict = "Unknown snapshot item"
	ErrItemAdd      Conflict = "Could not add the snapshot item"
	ErrItemRetire   Conflict = "Could not retire the snapshot item"
	ErrItemInactive Conflict = "The item is not active in this month"
	ErrNoSkarbonka  Conflict = "The skarbonka is not active in this month"
	// ErrHoldingChange refuses holdings that don't last.
	ErrHoldingChange Conflict = "A holding is unavailable"
)

// SaldaItem is an item of Salda over all months. Item is the same one in one month.
type SaldaItem struct {
	ID         string
	Name       string
	Kind       ItemKind
	ActiveFrom string
	// RetiredFrom is the first month without the item.
	RetiredFrom *string
	// AccountID is the only account of a skarbonka that was added with one.
	AccountID *string
	// Target is empty for any item but a skarbonka.
	Target Target
	// Position orders the items.
	Position int64
}

// activeThrough reports whether the item is there from from on, and at least until until.
func (i SaldaItem) activeThrough(from, until string) bool {
	return i.ActiveFrom <= from && (i.RetiredFrom == nil || *i.RetiredFrom >= until)
}

func (i SaldaItem) activeIn(month string) bool {
	return i.ActiveFrom <= month && (i.RetiredFrom == nil || *i.RetiredFrom > month)
}

// HoldingPeriod says what backs a skarbonka from from on, and before until.
type HoldingPeriod struct {
	SkarbonkaID string
	From        string
	Until       string
	HoldingIDs  []string
}

// HoldingPeriods are those of every skarbonka.
type HoldingPeriods []HoldingPeriod

func (h HoldingPeriods) in(skarbonkaID, month string) (HoldingPeriod, bool) {
	at := slices.IndexFunc(h, func(period HoldingPeriod) bool {
		return period.SkarbonkaID == skarbonkaID && period.From <= month && month < period.Until
	})
	if at < 0 {
		return HoldingPeriod{}, false
	}
	return h[at], true
}

// SaldaItems are all items of Salda, in their order.
type SaldaItems []SaldaItem

func (s SaldaItems) find(id string) (item SaldaItem, found bool) {
	at := slices.IndexFunc(s, func(item SaldaItem) bool { return item.ID == id })
	if at < 0 {
		return SaldaItem{}, false
	}
	return s[at], true
}

// Add returns an item to add, which comes from NewItem.Checked. It returns nil when the same
// item was already added.
func (s SaldaItems) Add(id string, item NewItem, periods HoldingPeriods, finished FinishedMonths) (*SaldaItem, error) {
	added := SaldaItem{ID: id, Name: item.Name, Kind: item.Kind, ActiveFrom: item.ActiveFrom, AccountID: item.AccountID, Target: item.Target}
	if existing, found := s.find(id); found {
		period, _ := periods.in(id, item.ActiveFrom)
		if existing.Name != added.Name || existing.Kind != added.Kind || existing.ActiveFrom != added.ActiveFrom ||
			!same(existing.AccountID, added.AccountID) || !existing.Target.equals(added.Target) ||
			len(item.HoldingIDs) > 0 && !slices.Equal(period.HoldingIDs, item.HoldingIDs) {
			return nil, ErrItemAdd
		}
		return nil, nil
	}
	if err := finished.CheckBalances(item.ActiveFrom); err != nil {
		return nil, err
	}
	if item.AccountID != nil {
		account, found := s.find(*item.AccountID)
		if !found || account.Kind != Account || !account.activeThrough(item.ActiveFrom, forever) {
			return nil, ErrItemAdd
		}
	}
	if !s.canBack(item.HoldingIDs, item.ActiveFrom, forever) {
		return nil, ErrHoldingChange
	}
	return &added, nil
}

// canBack reports whether the items are accounts and deposits that last from from until until.
func (s SaldaItems) canBack(ids []string, from, until string) bool {
	return !slices.ContainsFunc(ids, func(id string) bool {
		item, found := s.find(id)
		return !found || item.Kind != Account && item.Kind != Deposit || !item.activeThrough(from, until)
	})
}

// ChangeHoldings reports whether what backs a skarbonka changes from a month on, or refuses
// the change. The holdings come from CheckHoldings.
func (s SaldaItems) ChangeHoldings(id, month string, holdingIDs []string, periods HoldingPeriods, finished FinishedMonths) (changed bool, err error) {
	period, found := periods.in(id, month)
	switch {
	case !found:
		return false, ErrNoSkarbonka
	case slices.Equal(period.HoldingIDs, holdingIDs):
		return false, nil
	case finished.anyIn(month, period.Until):
		return false, finished.refusal()
	case !s.canBack(holdingIDs, month, period.Until):
		return false, ErrHoldingChange
	}
	return true, nil
}

// ActiveIn returns an item, or refuses one that isn't in a month's snapshot.
func (s SaldaItems) ActiveIn(id, month string) (SaldaItem, error) {
	item, found := s.find(id)
	if !found || !item.activeIn(month) {
		return SaldaItem{}, ErrItemInactive
	}
	return item, nil
}

// RetirementBlockerKind says what still needs an item.
type RetirementBlockerKind string

const (
	// BlockedByFinishedMonth is the latest finished month, which has to be reopened first.
	BlockedByFinishedMonth RetirementBlockerKind = "finished-month"
	// BlockedByBalance is a balance other than zero at the end of the month before.
	BlockedByBalance      RetirementBlockerKind = "balance"
	BlockedByTransaction  RetirementBlockerKind = "transaction"
	BlockedByContribution RetirementBlockerKind = "recorded-contribution"
	// BlockedByLink is an entry whose amounts go to the item.
	BlockedByLink RetirementBlockerKind = "contribution-link"
	// BlockedBySkarbonka is a skarbonka that the item backs.
	BlockedBySkarbonka RetirementBlockerKind = "skarbonka"
)

// RetirementBlocker is something that still needs an item from its retirement month on.
type RetirementBlocker struct {
	Kind RetirementBlockerKind
	// Name is that of the entry or skarbonka.
	Name string
	// Month is the one to look at: the first in which the item is needed, unless its kind says
	// otherwise.
	Month string
}

// ItemInUse refuses to retire an item that something still needs.
type ItemInUse struct{ Blockers []RetirementBlocker }

func (i ItemInUse) Error() string { return ErrItemRetire.Error() }

// Retire refuses to retire an item from a month on. It returns ItemInUse with everything
// that still needs the item. From the month of its opening transaction, an item that has
// nothing else can go whatever its balance is. unusedOpening is then the ID of that
// transaction, which has to go too, as the item isn't there in its month any more.
func (s SaldaItems) Retire(id, month string, transactions Transactions, periods HoldingPeriods, entries BudgetEntries, finished FinishedMonths) (unusedOpening *string, err error) {
	item, found := s.find(id)
	var blockers []RetirementBlocker
	block := func(kind RetirementBlockerKind, name, from string) {
		blockers = append(blockers, RetirementBlocker{kind, name, from})
	}
	until := forever
	if found && item.RetiredFrom != nil {
		until = *item.RetiredFrom
	}
	if found && finished.anyIn(month, until) {
		block(BlockedByFinishedMonth, "", slices.Max(finished))
	}
	of := transactions.of(id)
	if len(of) == 1 && of[0].IsOpening && of[0].Month() == month {
		unusedOpening = &of[0].ID
	} else {
		previous := monthBefore(month)
		if balance := of.balance(previous); balance != nil && *balance != 0 {
			block(BlockedByBalance, "", previous)
		}
		for _, transaction := range of {
			switch {
			case transaction.Month() < month:
			case transaction.Contribution != nil:
				block(BlockedByContribution, "", transaction.Month())
			default:
				block(BlockedByTransaction, "", transaction.Month())
			}
		}
	}
	for _, entry := range entries {
		for i, destination := range entry.Destinations {
			replaced := i+1 < len(entry.Destinations) && entry.Destinations[i+1].From <= month
			applies := destination.From >= month || !entry.Imported && !replaced
			if destination.ItemID != nil && *destination.ItemID == id && applies && !entry.retiredBy(max(month, destination.From)) {
				block(BlockedByLink, entry.Name, max(destination.From, month))
			}
		}
	}
	for _, period := range periods {
		if period.Until > month && slices.Contains(period.HoldingIDs, id) {
			skarbonka, _ := s.find(period.SkarbonkaID)
			block(BlockedBySkarbonka, skarbonka.Name, max(period.From, month))
		}
	}
	if len(blockers) > 0 {
		return nil, ItemInUse{firstOfEach(blockers)}
	}
	if !found || item.ActiveFrom > month || item.RetiredFrom != nil && *item.RetiredFrom != month {
		return nil, ErrItemRetire
	}
	return unusedOpening, nil
}

// firstOfEach keeps the earliest blocker of each kind and name.
func firstOfEach(blockers []RetirementBlocker) []RetirementBlocker {
	slices.SortFunc(blockers, func(a, b RetirementBlocker) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Month, b.Month))
	})
	return slices.CompactFunc(blockers, func(a, b RetirementBlocker) bool { return a.Kind == b.Kind && a.Name == b.Name })
}

// Rename returns an item's new name as it is stored.
func (s SaldaItems) Rename(id, name string) (string, error) {
	name, err := checkName(name)
	if err != nil {
		return "", err
	}
	if _, found := s.find(id); !found {
		return "", ErrItemUnknown
	}
	return name, nil
}

// Reorder returns the places that put the listed items in the order of ids, within the
// places they hold.
func (s SaldaItems) Reorder(ids []string) ([]Place, error) {
	places := make([]Place, 0, len(s))
	for _, item := range s {
		places = append(places, Place{ID: item.ID, Position: item.Position})
	}
	return reorder(places, ids, ErrItemRepeated, ErrItemUnknown)
}
