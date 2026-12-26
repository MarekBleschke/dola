package domain

import (
	"strings"
	"unicode/utf8"
)

const (
	ErrTargetAmount Invalid = "The target amount must be more than zero and not too large"
	ErrTargetMonth  Invalid = "Invalid target month"
	ErrTargetNote   Invalid = "The note can have up to 500 characters"
	ErrTargetKind   Invalid = "Only a skarbonka can have a target amount, a target month or a note"

	// ErrNotSkarbonka refuses to edit the target of another kind of item.
	ErrNotSkarbonka Conflict = "Only a skarbonka can have a target amount, a target month or a note"
)

const maxTargetNote = 500

// Target is what a skarbonka is saved for. It belongs to the whole skarbonka, like its name,
// and each part is optional.
type Target struct {
	AmountGrosz *int64
	// Month is the one by whose end the amount should be there. It may be in the past.
	Month *string
	// Note may be empty.
	Note string
}

// checked returns the target with its note trimmed, or refuses it.
func (t Target) checked() (Target, error) {
	if t.AmountGrosz != nil && (*t.AmountGrosz <= 0 || *t.AmountGrosz > maxAmountGrosz) {
		return Target{}, ErrTargetAmount
	}
	if t.Month != nil {
		if _, err := ParseMonth(*t.Month); err != nil {
			return Target{}, ErrTargetMonth
		}
	}
	t.Note = strings.TrimSpace(t.Note)
	if utf8.RuneCountInString(t.Note) > maxTargetNote {
		return Target{}, ErrTargetNote
	}
	return t, nil
}

func (t Target) equals(other Target) bool {
	return same(t.AmountGrosz, other.AmountGrosz) && same(t.Month, other.Month) && t.Note == other.Note
}

// FieldEdit is what to do with a value that may be missing. The zero FieldEdit leaves it as
// it is, and an edit without a Value clears it.
type FieldEdit[T any] struct {
	IsEdited bool
	Value    *T
}

// TargetEdit is what to change in a target. The rest stays as it is, so that an edit never
// undoes another one that it knows nothing about.
type TargetEdit struct {
	AmountGrosz FieldEdit[int64]
	Month       FieldEdit[string]
	// Note is nil to leave the note as it is, and empty to clear it.
	Note *string
}

// EditTarget returns a skarbonka's target with the edit made, or refuses it.
func (s SaldaItems) EditTarget(id string, edit TargetEdit) (Target, error) {
	item, found := s.find(id)
	if !found {
		return Target{}, ErrItemUnknown
	}
	if item.Kind != Skarbonka {
		return Target{}, ErrNotSkarbonka
	}
	target := item.Target
	if edit.AmountGrosz.IsEdited {
		target.AmountGrosz = edit.AmountGrosz.Value
	}
	if edit.Month.IsEdited {
		target.Month = edit.Month.Value
	}
	if edit.Note != nil {
		target.Note = *edit.Note
	}
	return target.checked()
}

// TargetStatus says how a skarbonka's balance stands against its target, when there is
// something to say.
type TargetStatus string

const (
	TargetReached TargetStatus = "reached"
	TargetOverdue TargetStatus = "overdue"
)

// targetStatus compares the balance in month with the target. A skarbonka that had its
// amount before the month isn't overdue once it is spent.
func (e SnapshotEntry) targetStatus(month string) TargetStatus {
	balance, contribution := e.AmountGrosz, e.SuggestedContributionGrosz
	switch {
	case e.Target.AmountGrosz == nil || balance == nil:
		return ""
	case *balance >= *e.Target.AmountGrosz:
		return TargetReached
	case contribution != nil && *contribution > 0 && month > *e.Target.Month:
		return TargetOverdue
	default:
		return ""
	}
}

// suggestContribution returns how much to add to a skarbonka in month to reach its target.
// It starts from the balance before the month's own transactions, so that recording them
// doesn't change it. An opening transaction counts as the balance to start from.
func (e SnapshotEntry) suggestContribution(month string) *int64 {
	if e.Target.AmountGrosz == nil || e.Target.Month == nil || e.AmountGrosz == nil {
		return nil
	}
	start := *e.AmountGrosz
	for _, transaction := range e.Transactions {
		if !transaction.IsOpening {
			start -= transaction.AmountGrosz
		}
	}
	missing := max(*e.Target.AmountGrosz-start, 0)
	if months := monthsThrough(month, *e.Target.Month); months > 0 {
		missing = perMonthRoundedUp(missing, months)
	}
	return &missing
}

// perMonthRoundedUp spreads an amount over a number of months, rounding up to whole złoty.
func perMonthRoundedUp(amountGrosz, months int64) int64 {
	perMonth := months * 100
	return (amountGrosz + perMonth - 1) / perMonth * 100
}

// monthsThrough counts the months from one valid month through another, both included. It is
// zero or less when the other one is earlier.
func monthsThrough(from, to string) int64 {
	first, _ := ParseMonth(from)
	last, _ := ParseMonth(to)
	return int64((last.Year()-first.Year())*12 + int(last.Month()-first.Month()) + 1)
}
