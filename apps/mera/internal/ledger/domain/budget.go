package domain

import (
	"strings"
	"time"
)

const (
	ErrEntry          Invalid = "Invalid budget entry"
	ErrRuleDefault    Invalid = "Only fixed entries require a default amount"
	ErrRuleWeeklyKind Invalid = "Only fixed entries can recur weekly"
	ErrRuleNoPayday   Invalid = "A weekly entry needs a payday"
	ErrRulePayday     Invalid = "Only weekly entries have a payday"
)

// OriginalEntryID is the standalone monthly amount that Mera started with. It is kept
// as an entry, but has no role in the budget.
const OriginalEntryID = "monthly-amount"

// BillsEntryID is the opłaty entry, "Opłaty miesięczne". Both its planned and its recorded amount
// are what the opłaty charge in the month, and the owner can only move it. What is stored as its
// planned override is the amount that a finished month was finished with.
const BillsEntryID = "monthly-bills"

// Direction says whether an entry brings money in or takes it out.
type Direction string

const (
	Income  Direction = "income"
	Expense Direction = "expense"
)

// EntryType says what an entry is in one month. It is worked out and never stored.
type EntryType string

const (
	IncomeEntry  EntryType = "income"
	ExpenseEntry EntryType = "expense"
	// ContributionEntry is an expense whose amount goes to an item of Salda.
	ContributionEntry EntryType = "contribution"
)

// Kind says where an entry's planned amount comes from.
type Kind string

const (
	// Fixed entries have a recurring default.
	Fixed Kind = "fixed"
	// Variable entries are recorded by hand and have no plan.
	Variable Kind = "variable"
)

// Cadence says how often a fixed entry's default recurs.
type Cadence string

const (
	Monthly Cadence = "monthly"
	Weekly  Cadence = "weekly"
)

// Rule is how an entry is planned from some month on.
type Rule struct {
	Kind Kind
	// DefaultAmountGrosz is a fixed entry's default for a month, or for each payday
	// when it has one.
	DefaultAmountGrosz *int64
	// Payday is the weekday, such as "monday", on which a weekly entry recurs.
	Payday *string
}

// NewRule checks a rule. No cadence means monthly.
func NewRule(kind Kind, defaultAmountGrosz *int64, cadence Cadence, payday *string) (Rule, error) {
	switch {
	case (kind == Fixed) != (defaultAmountGrosz != nil):
		return Rule{}, ErrRuleDefault
	case cadence == Weekly && kind != Fixed:
		return Rule{}, ErrRuleWeeklyKind
	case cadence == Weekly && payday == nil:
		return Rule{}, ErrRuleNoPayday
	case cadence != Weekly && payday != nil:
		return Rule{}, ErrRulePayday
	}
	return Rule{Kind: kind, DefaultAmountGrosz: defaultAmountGrosz, Payday: payday}, nil
}

// Cadence returns how often the default recurs, or "" when the rule has none.
func (r Rule) Cadence() Cadence {
	switch {
	case r.Kind != Fixed:
		return ""
	case r.Payday != nil:
		return Weekly
	default:
		return Monthly
	}
}

// Entry is a budget entry as it stands in one month, with what is stored for it there.
type Entry struct {
	ID        string
	Name      string
	Direction Direction
	// Rule is the one that applies in the month.
	Rule
	// Imported entries come from the Excel history and count only in the months they
	// were mapped for.
	Imported             bool
	PlannedOverrideGrosz *int64
	RecordedAmountGrosz  *int64
	// Destination is where the month's amount goes, or nil when it goes to no item.
	Destination *Destination
}

// Destination is the Salda item that an entry's amount goes to.
type Destination struct {
	ID string
	// Name is empty in an entry to add.
	Name string
}

// Type returns what the entry is in its month.
func (e Entry) Type() EntryType {
	switch {
	case e.Direction == Income:
		return IncomeEntry
	case e.Destination != nil:
		return ContributionEntry
	default:
		return ExpenseEntry
	}
}

// NewEntry checks a new entry and returns it with its name trimmed. The rule comes
// from NewRule. Whether the destination fits is for BudgetEntries.Add to check.
func NewEntry(id, name string, direction Direction, rule Rule, destination *Destination) (Entry, error) {
	name = strings.TrimSpace(name)
	if name == "" || id == OriginalEntryID || id == BillsEntryID {
		return Entry{}, ErrEntry
	}
	return Entry{ID: id, Name: name, Direction: direction, Rule: rule, Destination: destination}, nil
}

// BillsPlannedAmount returns the planned amount of the opłaty entry, or nil when the month has none.
func (b Budget) BillsPlannedAmount() *int64 {
	for _, entry := range b.Entries {
		if entry.ID == BillsEntryID {
			return entry.PlannedAmountGrosz
		}
	}
	return nil
}

// PlannedEntry is an entry with its planned amount for the month.
type PlannedEntry struct {
	Entry
	PlannedAmountGrosz *int64
	// PaydaysInMonth and MonthlyDefaultGrosz, the rate times the paydays, are only
	// given for a weekly entry.
	PaydaysInMonth      *int
	MonthlyDefaultGrosz *int64
}

// Budget is Budżet in one month.
type Budget struct {
	Month   string
	Entries []PlannedEntry
}

// PlanBudget works out a month's planned amounts. The entries are the ones that apply in
// the month, and keep their order.
func PlanBudget(month string, entries []Entry) Budget {
	budget := Budget{Month: month}
	for _, entry := range entries {
		budget.Entries = append(budget.Entries, entry.plan(month))
	}
	return budget
}

// plan returns the entry with its planned amount: the month's override, or else a fixed
// entry's default. Only fixed and imported entries can be overridden.
func (e Entry) plan(month string) PlannedEntry {
	planned := PlannedEntry{Entry: e}
	if e.Kind == Fixed {
		planned.PlannedAmountGrosz = e.DefaultAmountGrosz
		if e.Payday != nil {
			planned.PaydaysInMonth, planned.MonthlyDefaultGrosz = e.weeklyDefault(month)
			planned.PlannedAmountGrosz = planned.MonthlyDefaultGrosz
		}
	}
	if e.PlannedOverrideGrosz != nil && (e.Kind == Fixed || e.Imported) {
		planned.PlannedAmountGrosz = e.PlannedOverrideGrosz
	}
	// The opłaty entry's plan comes from Opłaty, so it isn't an override of the owner's, and it is
	// the final amount too.
	if e.ID == BillsEntryID {
		planned.PlannedOverrideGrosz, planned.RecordedAmountGrosz = nil, planned.PlannedAmountGrosz
	}
	return planned
}

// weeklyDefault returns the month's paydays and the weekly rate times their number.
func (r Rule) weeklyDefault(month string) (paydays *int, defaultGrosz *int64) {
	count, ok := paydaysIn(month, *r.Payday)
	if !ok || r.DefaultAmountGrosz == nil {
		return nil, nil
	}
	total := *r.DefaultAmountGrosz * int64(count)
	return &count, &total
}

var weekdays = map[string]time.Weekday{
	"monday": time.Monday, "tuesday": time.Tuesday, "wednesday": time.Wednesday, "thursday": time.Thursday,
	"friday": time.Friday, "saturday": time.Saturday, "sunday": time.Sunday,
}

// paydaysIn counts the days of a month that fall on payday.
func paydaysIn(month, payday string) (int, bool) {
	first, err := time.Parse("2006-01", month)
	weekday, ok := weekdays[payday]
	if err != nil || !ok {
		return 0, false
	}
	days := first.AddDate(0, 1, -1).Day()
	offset := (int(weekday) - int(first.Weekday()) + 7) % 7
	return (days-offset-1)/7 + 1, true
}
