package domain

import "slices"

// BlockerKind says what a month is missing.
type BlockerKind string

const (
	// BudgetAmount is an entry without a recorded amount.
	BudgetAmount BlockerKind = "budget-amount"
	// MissingBalance is an item without a balance.
	MissingBalance BlockerKind = "missing-balance"
	// EarlierMonthOpen is an earlier month that has to be finished first.
	EarlierMonthOpen BlockerKind = "earlier-month-open"
	// LaterMonthFinished is a later month that has to be reopened first.
	LaterMonthFinished BlockerKind = "later-month-finished"
)

// Blocker is one thing missing from a month, with the entry or item it belongs to. When it
// is another month, both ID and Name are that month.
type Blocker struct {
	Kind BlockerKind
	ID   string
	Name string
}

// Completion says what keeps a month from being finished or reopened.
type Completion struct {
	Blockers []Blocker
	// Shortage and Unchecked are what the owner has to review: a skarbonka shortage, and the
	// balances that weren't checked. They are only given once there are no blockers, and
	// always together, so that one review can answer both.
	Shortage  *Coverage
	Unchecked []UncheckedBalance
}

// UncheckedBalance is an item whose balance the owner didn't check in the month.
type UncheckedBalance struct {
	ID   string
	Name string
}

// Review is what the owner has seen and accepts in a month to finish.
type Review struct {
	// ShortageToken is that of the skarbonka shortage, if any.
	ShortageToken string
	// UncheckedIDs are the items whose balances may stay unchecked.
	UncheckedIDs []string
}

// accepts reports whether the owner has seen everything there is to review.
func (r Review) accepts(shortage *Coverage, unchecked []UncheckedBalance) bool {
	return (shortage == nil || shortage.ReviewToken == r.ShortageToken) &&
		!slices.ContainsFunc(unchecked, func(balance UncheckedBalance) bool { return !slices.Contains(r.UncheckedIDs, balance.ID) })
}

// Ready reports whether the month can be finished or reopened.
func (c Completion) Ready() bool {
	return len(c.Blockers) == 0 && c.Shortage == nil && len(c.Unchecked) == 0
}

// CheckReopening checks whether a finished month can be reopened: only the latest can.
func CheckReopening(month string, finished FinishedMonths) Completion {
	if later := finished.finishedAfter(month); later != nil {
		return Completion{Blockers: []Blocker{{LaterMonthFinished, *later, *later}}}
	}
	return Completion{}
}

// CheckCompletion checks whether a month can be finished. review is what the owner has
// already accepted.
func CheckCompletion(budget Budget, snapshot Snapshot, finished FinishedMonths, review Review) Completion {
	var blockers []Blocker
	if earlier := finished.openBefore(snapshot.Month); earlier != nil {
		blockers = append(blockers, Blocker{EarlierMonthOpen, *earlier, *earlier})
	}
	for _, entry := range budget.Entries {
		if entry.ID != OriginalEntryID && entry.RecordedAmountGrosz == nil {
			blockers = append(blockers, Blocker{BudgetAmount, entry.ID, entry.Name})
		}
	}
	for _, entry := range snapshot.Entries {
		if entry.AmountGrosz == nil {
			blockers = append(blockers, Blocker{MissingBalance, entry.ID, entry.Name})
		}
	}
	if len(blockers) > 0 {
		return Completion{Blockers: blockers}
	}
	var shortage *Coverage
	if coverage := snapshot.Coverage; coverage != nil && coverage.ShortageGrosz > 0 {
		shortage = coverage
	}
	unchecked := snapshot.unchecked()
	if review.accepts(shortage, unchecked) {
		return Completion{}
	}
	return Completion{Shortage: shortage, Unchecked: unchecked}
}
