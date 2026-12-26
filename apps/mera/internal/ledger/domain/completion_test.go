package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

func TestFinishingReportsEveryMissingRequirement(t *testing.T) {
	entry := func(id string, kind domain.Kind, recorded *int64) domain.Entry {
		return domain.Entry{ID: id, Name: "Entry " + id, Direction: domain.Expense, Rule: domain.Rule{Kind: kind}, RecordedAmountGrosz: recorded}
	}
	budget := domain.PlanBudget("2026-02", []domain.Entry{
		entry(domain.OriginalEntryID, domain.Variable, nil),
		entry("fwn", domain.Variable, nil),
		entry("bills", domain.Variable, nil),
		entry("food", domain.Variable, grosz(0)),
	})
	snapshot := snapshotOf(item("cash", domain.Cash, nil), item("account", domain.Account, grosz(0)))
	got := domain.CheckCompletion(budget, snapshot, domain.FinishedMonths{"2025-12"}, domain.Review{})
	requireEqual(t, got, domain.Completion{Blockers: []domain.Blocker{
		{Kind: domain.EarlierMonthOpen, ID: "2026-01", Name: "2026-01"},
		{Kind: domain.BudgetAmount, ID: "fwn", Name: "Entry fwn"},
		{Kind: domain.BudgetAmount, ID: "bills", Name: "Entry bills"},
		{Kind: domain.MissingBalance, ID: "cash", Name: "Item cash"},
	}})
	requireEqual(t, got.Ready(), false)
}

// checkedOf is a snapshot of entries whose balances are all checked.
func checkedOf(entries ...domain.SnapshotEntry) domain.Snapshot {
	records := recordsOf("2026-02", entries...)
	records.CheckedGrosz = map[string]int64{}
	for _, entry := range entries {
		records.CheckedGrosz[entry.ID] = *entry.AmountGrosz
	}
	return domain.NewSnapshot(february, records)
}

func TestFinishingNeedsTheShownShortageReviewed(t *testing.T) {
	short := checkedOf(item("account", domain.Account, grosz(1)), item("f", domain.Skarbonka, grosz(3), "account"))
	token := short.Coverage.ReviewToken
	check := func(token string) domain.Completion {
		return domain.CheckCompletion(domain.Budget{}, short, nil, domain.Review{ShortageToken: token})
	}
	requireEqual(t, check(""), domain.Completion{Shortage: short.Coverage})
	requireEqual(t, check("outdated").Ready(), false)
	requireEqual(t, check(token).Ready(), true)

	// Blockers come first: filling them in can change the shortage.
	blocked := domain.PlanBudget("2026-02", []domain.Entry{{ID: "bills", Rule: domain.Rule{Kind: domain.Variable}}})
	if got := domain.CheckCompletion(blocked, short, nil, domain.Review{ShortageToken: token}); len(got.Blockers) != 1 || got.Shortage != nil {
		t.Errorf("completion = %+v, want only the blocker", got)
	}
}

func TestFinishingListsTheBalancesThatWereNotChecked(t *testing.T) {
	var entries []domain.SnapshotEntry
	for _, kind := range []domain.ItemKind{domain.Account, domain.Deposit, domain.Skarbonka, domain.Cash, domain.Investment, domain.Asset, domain.Liability} {
		entries = append(entries, item(string(kind), kind, grosz(5)))
	}
	unchecked := snapshotOf(entries...)
	check := func(snapshot domain.Snapshot, accepted ...string) domain.Completion {
		return domain.CheckCompletion(domain.Budget{}, snapshot, nil, domain.Review{UncheckedIDs: accepted})
	}
	listed := domain.Completion{Unchecked: []domain.UncheckedBalance{
		{ID: "account", Name: "Item account"}, {ID: "deposit", Name: "Item deposit"}, {ID: "cash", Name: "Item cash"},
		{ID: "investment", Name: "Item investment"}, {ID: "liability", Name: "Item liability"},
	}}
	requireEqual(t, check(unchecked), listed)
	requireEqual(t, listed.Ready(), false)
	// The owner accepts the ones they saw, so one that came later is listed again with them.
	requireEqual(t, check(unchecked, "account", "deposit", "cash", "investment"), listed)
	requireEqual(t, check(unchecked, "account", "deposit", "cash", "investment", "liability", "gone").Ready(), true)
	requireEqual(t, check(checkedOf(entries...)).Ready(), true)

	blocked := snapshotOf(append(entries, item("empty", domain.Cash, nil))...)
	if got := check(blocked); len(got.Blockers) != 1 || got.Unchecked != nil {
		t.Errorf("completion = %+v, want only the blocker", got)
	}
}

func TestFinishingAsksAboutAShortageAndUncheckedBalancesTogether(t *testing.T) {
	snapshot := snapshotOf(item("account", domain.Account, grosz(1)), item("f", domain.Skarbonka, grosz(3), "account"))
	token := snapshot.Coverage.ReviewToken
	both := domain.Completion{Shortage: snapshot.Coverage, Unchecked: []domain.UncheckedBalance{{ID: "account", Name: "Item account"}}}
	for name, tt := range map[string]struct {
		review domain.Review
		want   domain.Completion
	}{
		"neither reviewed":         {domain.Review{}, both},
		"only the shortage":        {domain.Review{ShortageToken: token}, both},
		"only the balances":        {domain.Review{UncheckedIDs: []string{"account"}}, both},
		"another shortage by then": {domain.Review{ShortageToken: "outdated", UncheckedIDs: []string{"account"}}, both},
		"both":                     {domain.Review{ShortageToken: token, UncheckedIDs: []string{"account"}}, domain.Completion{}},
	} {
		t.Run(name, func(t *testing.T) {
			requireEqual(t, domain.CheckCompletion(domain.Budget{}, snapshot, nil, tt.review), tt.want)
		})
	}
}
