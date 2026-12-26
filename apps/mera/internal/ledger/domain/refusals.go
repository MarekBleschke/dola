package domain

// Invalid refuses a change that is wrong whatever the ledger holds.
type Invalid string

func (i Invalid) Error() string { return string(i) }

// Conflict refuses a change that doesn't fit what the ledger holds now.
type Conflict string

func (c Conflict) Error() string { return string(c) }

// RefusalReason says why the ledger refuses a change, when the owner can do something
// about it.
type RefusalReason string

const (
	// MonthFinished is a change that a finished month keeps from being made. The month is
	// the one to reopen first, which is always the latest finished one.
	MonthFinished RefusalReason = "month-finished"
	// DebtBelowZero is a debt whose balance would go below zero in the month.
	DebtBelowZero RefusalReason = "debt-below-zero"
	// NoBalance is an item without a balance, which has to be set first.
	NoBalance RefusalReason = "no-balance"
	// BeforeOpening is a change before the opening transaction, which is in the month.
	BeforeOpening RefusalReason = "before-opening"
	// OpeningNeeded is an opening transaction that others, from the month on, follow.
	OpeningNeeded RefusalReason = "opening-needed"
	// DeletedWithBalance is an item that is deleted from the month on, and would end the one
	// before with a balance other than zero, or with more of one than it was left with.
	DeletedWithBalance RefusalReason = "deleted-with-balance"
	// ContributionBeforeOpening is a contribution that Budżet records before the opening
	// transaction of its item, which is in the month.
	ContributionBeforeOpening RefusalReason = "contribution-before-opening"
	// PairNotAllowed is a pair of transactions of items that no change joins in the month.
	PairNotAllowed RefusalReason = "pair-not-allowed"
)

// Refused refuses a change that doesn't fit what the ledger holds now, with the month that
// it is about, if any.
type Refused struct {
	Reason RefusalReason
	Month  string
	// Item is the name of the item that refuses, when the owner is changing something else: the
	// other item of a pair, or an entry of Budżet.
	Item string
}

func (r Refused) Error() string {
	return map[RefusalReason]string{
		MonthFinished:             "A finished month doesn't allow the change: reopen the latest one first",
		DebtBelowZero:             "The balance of a debt can't go below zero",
		NoBalance:                 "The item has no balance yet: set its amount first",
		BeforeOpening:             "The item has no balance before its opening transaction",
		OpeningNeeded:             "Other transactions follow the opening one",
		DeletedWithBalance:        "A deleted item can't be left with a balance",
		ContributionBeforeOpening: "The item of the contribution has no balance before its opening transaction",
		PairNotAllowed:            "No transaction can join these two items in this month",
	}[r.Reason]
}
