package domain

import (
	"slices"
	"strings"
)

// FWNKind says how an FWN expense returns.
type FWNKind string

const (
	// FWNRecurring is an expense with an annual cost.
	FWNRecurring FWNKind = "recurring"
	// FWNOneOff is an expense of one year only.
	FWNOneOff FWNKind = "one-off"
)

const (
	ErrFWNNameEmpty    Invalid  = "The name cannot be empty"
	ErrFWNNameTaken    Conflict = "An expense of this kind with this name already exists in the year"
	ErrFWNExists       Conflict = "The expense already exists"
	ErrFWNUnknown      Conflict = "Unknown FWN expense"
	ErrFWNOrderRepeats Invalid  = "Each expense may appear only once"
	ErrFWNCopySameYear Invalid  = "Choose a different source year"
	ErrFWNCopyOccupied Conflict = "Recurring expenses already exist in the target year"
	ErrFWNCopyClash    Conflict = "The copied expenses clash with the target year's expenses"
)

// FWNExpense belongs to one year's plan.
type FWNExpense struct {
	ID   string
	Kind FWNKind
	Name string
	// AmountGrosz is the annual cost of a recurring expense, or the cost of a one-off one.
	AmountGrosz int64
	Position    int64
}

// FWNExpenses are one year's expenses, in their order.
type FWNExpenses []FWNExpense

// Add checks a new expense and returns it as it is to be stored, after the others.
func (e FWNExpenses) Add(expense FWNExpense) (FWNExpense, error) {
	expense.Name = strings.TrimSpace(expense.Name)
	if err := e.checkName(expense); err != nil {
		return FWNExpense{}, err
	}
	if e.index(expense.ID) >= 0 {
		return FWNExpense{}, ErrFWNExists
	}
	return expense, nil
}

// Rename returns the expense with its new name.
func (e FWNExpenses) Rename(id, name string) (FWNExpense, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return FWNExpense{}, ErrFWNNameEmpty
	}
	expense, err := e.Find(id)
	if err != nil {
		return FWNExpense{}, err
	}
	expense.Name = name
	return expense, e.checkName(expense)
}

// SetAmount returns the expense with its new amount.
func (e FWNExpenses) SetAmount(id string, amountGrosz int64) (FWNExpense, error) {
	expense, err := e.Find(id)
	expense.AmountGrosz = amountGrosz
	return expense, err
}

// Find returns the expense with this ID.
func (e FWNExpenses) Find(id string) (FWNExpense, error) {
	at := e.index(id)
	if at < 0 {
		return FWNExpense{}, ErrFWNUnknown
	}
	return e[at], nil
}

// Reorder returns the new places of the listed expenses. The others keep theirs.
func (e FWNExpenses) Reorder(ids []string) ([]Place, error) {
	places := make([]Place, 0, len(e))
	for _, expense := range e {
		places = append(places, Place{expense.ID, expense.Position})
	}
	return reorder(places, ids, ErrFWNOrderRepeats, ErrFWNUnknown)
}

// CopyRecurringFrom returns another year's recurring expenses, in their order, to add
// after this year's own. A year that has recurring expenses takes no copies.
func (e FWNExpenses) CopyRecurringFrom(source FWNExpenses) ([]FWNExpense, error) {
	if e.hasRecurring() {
		return nil, ErrFWNCopyOccupied
	}
	var copies []FWNExpense
	for _, expense := range source {
		if expense.Kind != FWNRecurring {
			continue
		}
		if e.index(expense.ID) >= 0 {
			return nil, ErrFWNCopyClash
		}
		copies = append(copies, expense)
	}
	return copies, nil
}

func (e FWNExpenses) hasRecurring() bool {
	return slices.ContainsFunc(e, func(expense FWNExpense) bool { return expense.Kind == FWNRecurring })
}

func (e FWNExpenses) index(id string) int {
	return slices.IndexFunc(e, func(expense FWNExpense) bool { return expense.ID == id })
}

// checkName refuses a blank name, and one that another expense of the same kind has.
func (e FWNExpenses) checkName(named FWNExpense) error {
	if named.Name == "" {
		return ErrFWNNameEmpty
	}
	if slices.ContainsFunc(e, func(other FWNExpense) bool {
		return other.ID != named.ID && other.Kind == named.Kind && sameName(other.Name, named.Name)
	}) {
		return ErrFWNNameTaken
	}
	return nil
}

// FWNPlan is one year's plan and what it suggests contributing each month.
type FWNPlan struct {
	Year             int
	Recurring        []FWNExpense
	OneOff           []FWNExpense
	AnnualCostsGrosz int64
	// SuggestedMonthlyGrosz is the annual costs over 12, rounded down.
	SuggestedMonthlyGrosz int64
	// RecurringInPreviousYear says there are recurring expenses to copy.
	RecurringInPreviousYear bool
}

// PlanFWN makes a year's plan from its expenses and those of the year before.
func PlanFWN(year int, expenses, previousYear FWNExpenses) FWNPlan {
	plan := FWNPlan{Year: year, RecurringInPreviousYear: previousYear.hasRecurring()}
	for _, expense := range expenses {
		if expense.Kind == FWNRecurring {
			plan.Recurring = append(plan.Recurring, expense)
		} else {
			plan.OneOff = append(plan.OneOff, expense)
		}
		plan.AnnualCostsGrosz += expense.AmountGrosz
	}
	plan.SuggestedMonthlyGrosz = plan.AnnualCostsGrosz / 12
	return plan
}
