package domain_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
)

func requireEqual(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func requireRefusals(t *testing.T, tests map[string]struct{ got, want error }) {
	t.Helper()
	for name, tt := range tests {
		if !errors.Is(tt.got, tt.want) {
			t.Errorf("%s: %v, want %v", name, tt.got, tt.want)
		}
	}
}

// refusal drops the value that comes with an error.
func refusal[T any](_ T, err error) error { return err }

var year = domain.FWNExpenses{
	{ID: "insurance", Kind: domain.FWNRecurring, Name: "Ubezpieczenie", AmountGrosz: 120000, Position: 1},
	{ID: "trip", Kind: domain.FWNOneOff, Name: "Wyjazd", AmountGrosz: 120011, Position: 4},
	{ID: "tyres", Kind: domain.FWNRecurring, Name: "Opony", AmountGrosz: 0, Position: 9},
}

func TestFWNSuggestsATwelfthOfAnnualCostsRoundedDown(t *testing.T) {
	plan := domain.PlanFWN(2026, year, nil)
	requireEqual(t, plan, domain.FWNPlan{
		Year:                  2026,
		Recurring:             []domain.FWNExpense{year[0], year[2]},
		OneOff:                []domain.FWNExpense{year[1]},
		AnnualCostsGrosz:      240011,
		SuggestedMonthlyGrosz: 20000,
	})
	if !domain.PlanFWN(2027, nil, year).RecurringInPreviousYear {
		t.Error("2027 doesn't see the recurring expenses of 2026")
	}
	if domain.PlanFWN(2027, nil, year[1:2]).RecurringInPreviousYear {
		t.Error("a one-off expense counts as recurring")
	}
}

func TestFWNChangesReturnTheExpenseToStore(t *testing.T) {
	added, err := year.Add(domain.FWNExpense{ID: "claim", Kind: domain.FWNOneOff, Name: " ubezpieczenie ", AmountGrosz: 5})
	requireEqual(t, err, nil)
	requireEqual(t, added, domain.FWNExpense{ID: "claim", Kind: domain.FWNOneOff, Name: "ubezpieczenie", AmountGrosz: 5})

	renamed, err := year.Rename("tyres", " OPONY ")
	requireEqual(t, err, nil)
	requireEqual(t, renamed, domain.FWNExpense{ID: "tyres", Kind: domain.FWNRecurring, Name: "OPONY", Position: 9})

	changed, err := year.SetAmount("tyres", 700)
	requireEqual(t, err, nil)
	requireEqual(t, changed, domain.FWNExpense{ID: "tyres", Kind: domain.FWNRecurring, Name: "Opony", AmountGrosz: 700, Position: 9})
}

func TestFWNRefusesWhatDoesNotFitTheYear(t *testing.T) {
	recurring := func(id, name string) domain.FWNExpense {
		return domain.FWNExpense{ID: id, Kind: domain.FWNRecurring, Name: name}
	}
	requireRefusals(t, map[string]struct{ got, want error }{
		"blank name":           {refusal(year.Add(recurring("x", "  "))), domain.ErrFWNNameEmpty},
		"taken name":           {refusal(year.Add(recurring("x", " OPONY"))), domain.ErrFWNNameTaken},
		"taken ID":             {refusal(year.Add(recurring("tyres", "Nowe"))), domain.ErrFWNExists},
		"blank rename":         {refusal(year.Rename("tyres", " ")), domain.ErrFWNNameEmpty},
		"rename to taken name": {refusal(year.Rename("tyres", "UBEZPIECZENIE")), domain.ErrFWNNameTaken},
		"rename unknown":       {refusal(year.Rename("x", "Nowa")), domain.ErrFWNUnknown},
		"amount of unknown":    {refusal(year.SetAmount("x", 1)), domain.ErrFWNUnknown},
		"order repeats":        {refusal(year.Reorder([]string{"tyres", "tyres"})), domain.ErrFWNOrderRepeats},
		"order with unknown":   {refusal(year.Reorder([]string{"tyres", "x"})), domain.ErrFWNUnknown},
	})
}

func TestReorderedRowsShareThePlacesTheyHeld(t *testing.T) {
	places, err := year.Reorder([]string{"tyres", "insurance"})
	requireEqual(t, err, nil)
	requireEqual(t, places, []domain.Place{{ID: "tyres", Position: 1}, {ID: "insurance", Position: 9}})

	// Rows that held the same place get different ones.
	tied := domain.FWNExpenses{{ID: "a", Position: 3}, {ID: "b", Position: 3}, {ID: "c", Position: 3}}
	places, err = tied.Reorder([]string{"c", "b", "a"})
	requireEqual(t, err, nil)
	requireEqual(t, places, []domain.Place{{ID: "c", Position: 3}, {ID: "b", Position: 4}, {ID: "a", Position: 5}})
}

func TestFWNCopiesOnlyRecurringExpensesIntoAYearWithoutThem(t *testing.T) {
	copies, err := domain.FWNExpenses{{ID: "own", Kind: domain.FWNOneOff}}.CopyRecurringFrom(year)
	requireEqual(t, err, nil)
	requireEqual(t, copies, []domain.FWNExpense{year[0], year[2]})
	requireRefusals(t, map[string]struct{ got, want error }{
		"occupied": {refusal(year.CopyRecurringFrom(year)), domain.ErrFWNCopyOccupied},
		"clash":    {refusal(domain.FWNExpenses{{ID: "tyres", Kind: domain.FWNOneOff}}.CopyRecurringFrom(year)), domain.ErrFWNCopyClash},
	})
}
