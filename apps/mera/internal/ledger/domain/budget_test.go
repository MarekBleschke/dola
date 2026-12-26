package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

func fixed(defaultGrosz int64) domain.Rule {
	return domain.Rule{Kind: domain.Fixed, DefaultAmountGrosz: &defaultGrosz}
}

func weekly(rateGrosz int64, payday string) domain.Rule {
	return domain.Rule{Kind: domain.Fixed, DefaultAmountGrosz: &rateGrosz, Payday: &payday}
}

func TestPlannedAmountOfAnEntry(t *testing.T) {
	for name, tt := range map[string]struct {
		month string
		entry domain.Entry
		want  *int64
	}{
		"monthly":                    {"2026-01", domain.Entry{Rule: fixed(70000)}, grosz(70000)},
		"five Saturdays":             {"2026-01", domain.Entry{Rule: weekly(5000, "saturday")}, grosz(25000)},
		"four Saturdays":             {"2026-02", domain.Entry{Rule: weekly(5000, "saturday")}, grosz(20000)},
		"on the first and last days": {"2026-03", domain.Entry{Rule: weekly(6000, "tuesday")}, grosz(30000)},
		"leap February":              {"2028-02", domain.Entry{Rule: weekly(100, "tuesday")}, grosz(500)},
		"overridden for the month": {"2026-01",
			domain.Entry{Rule: weekly(5000, "saturday"), PlannedOverrideGrosz: grosz(0)}, grosz(0)},
		"variable": {"2026-01", domain.Entry{Rule: domain.Rule{Kind: domain.Variable}}, nil},
		// The override is left from when the entry was fixed.
		"variable with an old override": {"2026-01",
			domain.Entry{Rule: domain.Rule{Kind: domain.Variable}, PlannedOverrideGrosz: grosz(5)}, nil},
		"imported variable": {"2026-01",
			domain.Entry{Rule: domain.Rule{Kind: domain.Variable}, Imported: true, PlannedOverrideGrosz: grosz(5)}, grosz(5)},
		"imported fixed": {"2026-01", domain.Entry{Rule: fixed(70000), Imported: true}, grosz(70000)},
	} {
		got := domain.PlanBudget(tt.month, []domain.Entry{tt.entry}).Entries[0].PlannedAmountGrosz
		if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
			t.Errorf("%s: planned %v, want %v", name, got, tt.want)
		}
	}
}

func TestWeeklyEntryShowsItsPaydaysAndMonthlyDefault(t *testing.T) {
	entry := domain.Entry{Rule: weekly(6000, "tuesday"), PlannedOverrideGrosz: grosz(27000)}
	requireEqual(t, entry.Rule.Cadence(), domain.Weekly)
	requireEqual(t, domain.PlanBudget("2026-04", []domain.Entry{entry}).Entries[0], domain.PlannedEntry{
		Entry: entry, PlannedAmountGrosz: grosz(27000), PaydaysInMonth: new(4), MonthlyDefaultGrosz: grosz(24000),
	})
	requireEqual(t, fixed(1).Cadence(), domain.Monthly)
	requireEqual(t, domain.Rule{Kind: domain.Variable}.Cadence(), domain.Cadence(""))
}

func TestRuleNeedsAMatchingDefaultAndPayday(t *testing.T) {
	friday := "friday"
	rule, err := domain.NewRule(domain.Fixed, grosz(5), domain.Weekly, &friday)
	requireEqual(t, err, nil)
	requireEqual(t, rule, weekly(5, "friday"))
	rule, err = domain.NewRule(domain.Fixed, grosz(5), "", nil)
	requireEqual(t, err, nil)
	requireEqual(t, rule, fixed(5))

	requireRefusals(t, map[string]struct{ got, want error }{
		"fixed without a default":   {refusal(domain.NewRule(domain.Fixed, nil, "", nil)), domain.ErrRuleDefault},
		"variable with a default":   {refusal(domain.NewRule(domain.Variable, grosz(5), "", nil)), domain.ErrRuleDefault},
		"weekly variable":           {refusal(domain.NewRule(domain.Variable, nil, domain.Weekly, &friday)), domain.ErrRuleWeeklyKind},
		"weekly without a payday":   {refusal(domain.NewRule(domain.Fixed, grosz(5), domain.Weekly, nil)), domain.ErrRuleNoPayday},
		"monthly with a payday":     {refusal(domain.NewRule(domain.Fixed, grosz(5), domain.Monthly, &friday)), domain.ErrRulePayday},
		"no cadence, with a payday": {refusal(domain.NewRule(domain.Fixed, grosz(5), "", &friday)), domain.ErrRulePayday},
	})
}

func TestNewEntryIsCheckedAndItsNameTrimmed(t *testing.T) {
	rest := domain.Rule{Kind: domain.Variable}
	entry, err := domain.NewEntry("fwn", " FWN ", domain.Expense, rest, nil)
	requireEqual(t, err, nil)
	requireEqual(t, entry, domain.Entry{ID: "fwn", Name: "FWN", Direction: domain.Expense, Rule: rest})

	requireRefusals(t, map[string]struct{ got, want error }{
		"blank name":         {refusal(domain.NewEntry("x", " ", domain.Expense, rest, nil)), domain.ErrEntry},
		"the original entry": {refusal(domain.NewEntry("monthly-amount", "X", domain.Expense, rest, nil)), domain.ErrEntry},
		"year 0":             {domain.CheckMonth("0000-12"), domain.ErrYear},
		"year 1":             {domain.CheckMonth("0001-01"), nil},
	})
}
