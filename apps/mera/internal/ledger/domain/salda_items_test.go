package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

func salda(id string, kind domain.ItemKind, activeFrom string) domain.SaldaItem {
	return domain.SaldaItem{ID: id, Name: "Item " + id, Kind: kind, ActiveFrom: activeFrom}
}

func retiredItem(item domain.SaldaItem, month string) domain.SaldaItem {
	item.RetiredFrom = &month
	return item
}

func TestAddingAnItemIsRepeatableAndLeavesFinishedMonthsAlone(t *testing.T) {
	bank := "bank"
	items := domain.SaldaItems{salda("bank", domain.Account, "2026-01"), salda("deposit", domain.Deposit, "2026-01"),
		retiredItem(salda("closed", domain.Account, "2026-01"), "2026-09"), salda("pot", domain.Skarbonka, "2026-02")}
	periods := domain.HoldingPeriods{{SkarbonkaID: "pot", From: "2026-02", Until: "9999-13", HoldingIDs: []string{"bank"}}}
	finished := domain.FinishedMonths{"2026-01"}
	pot := domain.NewItem{Name: "Item pot", Kind: domain.Skarbonka, ActiveFrom: "2026-02", HoldingIDs: []string{"bank"}}
	add := func(id string, change func(*domain.NewItem)) error {
		item := pot
		change(&item)
		_, err := items.Add(id, item, periods, finished)
		return err
	}
	holding := func(ids ...string) func(*domain.NewItem) {
		return func(item *domain.NewItem) { item.HoldingIDs = ids }
	}
	account := func(id string) func(*domain.NewItem) {
		return func(item *domain.NewItem) { item.HoldingIDs, item.AccountID = nil, &id }
	}

	added, err := items.Add("new", domain.NewItem{Name: "Item new", Kind: domain.Skarbonka, ActiveFrom: "2026-02", AccountID: &bank}, periods, finished)
	requireEqual(t, err, nil)
	want := salda("new", domain.Skarbonka, "2026-02")
	want.AccountID = &bank
	requireEqual(t, added, &want)
	added, err = items.Add("pot", pot, periods, domain.FinishedMonths{"2026-02"})
	requireEqual(t, err, nil)
	requireEqual(t, added, (*domain.SaldaItem)(nil))

	requireRefusals(t, map[string]struct{ got, want error }{
		"backed by both":           {add("new", holding("bank", "deposit")), nil},
		"in a finished month":      {add("new", func(item *domain.NewItem) { item.ActiveFrom = "2026-01" }), lockedBy("2026-01")},
		"again, with another name": {add("pot", func(item *domain.NewItem) { item.Name = "X" }), domain.ErrItemAdd},
		"again, backed otherwise":  {add("pot", holding("deposit")), domain.ErrItemAdd},
		"again, with an account":   {add("pot", account("bank")), domain.ErrItemAdd},
		"in a deposit":             {add("new", account("deposit")), domain.ErrItemAdd},
		"in a closed account":      {add("new", account("closed")), domain.ErrItemAdd},
		"in an unknown account":    {add("new", account("nope")), domain.ErrItemAdd},
		"backed by a skarbonka":    {add("new", holding("pot")), domain.ErrHoldingChange},
		"backed by a closed one":   {add("new", holding("closed")), domain.ErrHoldingChange},
	})
}

func TestHoldingsChangeOnlyInOpenMonthsAndLastUntilTheNextOnes(t *testing.T) {
	items := domain.SaldaItems{salda("bank", domain.Account, "2026-01"), salda("deposit", domain.Deposit, "2026-02"),
		retiredItem(salda("closed", domain.Account, "2026-01"), "2026-04"), salda("home", domain.Asset, "2026-01")}
	periods := domain.HoldingPeriods{
		{SkarbonkaID: "pot", From: "2026-01", Until: "2026-04", HoldingIDs: []string{"bank"}},
		{SkarbonkaID: "pot", From: "2026-04", Until: "2026-08", HoldingIDs: []string{"deposit"}},
	}
	for name, tt := range map[string]struct {
		month    string
		holdings []string
		finished domain.FinishedMonths
		changed  bool
		want     error
	}{
		"changed":                        {"2026-02", []string{"deposit"}, domain.FinishedMonths{"2026-01", "2026-04"}, true, nil},
		"the same":                       {"2026-02", []string{"bank"}, domain.FinishedMonths{"2026-02"}, false, nil},
		"finished":                       {"2026-02", []string{"deposit"}, domain.FinishedMonths{"2026-03"}, false, lockedBy("2026-03")},
		"closed when the next ones come": {"2026-02", []string{"closed"}, nil, true, nil},
		"closed before":                  {"2026-04", []string{"closed"}, nil, false, domain.ErrHoldingChange},
		"not open yet":                   {"2026-01", []string{"deposit"}, nil, false, domain.ErrHoldingChange},
		"a house":                        {"2026-02", []string{"home"}, nil, false, domain.ErrHoldingChange},
		"unknown":                        {"2026-02", []string{"nope"}, nil, false, domain.ErrHoldingChange},
		"retired skarbonka":              {"2026-08", []string{"bank"}, nil, false, domain.ErrNoSkarbonka},
	} {
		changed, err := items.ChangeHoldings("pot", tt.month, tt.holdings, periods, tt.finished)
		if changed != tt.changed || err != tt.want {
			t.Errorf("%s: %v, %v, want %v, %v", name, changed, err, tt.changed, tt.want)
		}
	}
}

func TestRetiringAnItemNamesEverythingThatNeedsIt(t *testing.T) {
	bank, other := "bank", "other"
	link := func(entry domain.BudgetEntry, destinations ...domain.DatedDestination) domain.BudgetEntry {
		entry.Destinations = destinations
		return entry
	}
	rule := from("2026-01", variable)
	entries := domain.BudgetEntries{
		link(dated("in-force", rule), domain.DatedDestination{From: "2026-01", ItemID: &bank}, domain.DatedDestination{From: "2026-05"}),
		link(dated("later", rule), domain.DatedDestination{From: "2026-01"}, domain.DatedDestination{From: "2026-06", ItemID: &bank}),
		link(dated("replaced", rule), domain.DatedDestination{From: "2026-01", ItemID: &bank}, domain.DatedDestination{From: "2026-03", ItemID: &other}),
		link(retired(dated("retired", rule), "2026-03"), domain.DatedDestination{From: "2026-01", ItemID: &bank}),
		link(imported(dated("old", rule)), domain.DatedDestination{From: "2026-01", ItemID: &bank}),
		link(imported(dated("mapped", rule)), domain.DatedDestination{From: "2026-04", ItemID: &bank}),
	}
	periods := domain.HoldingPeriods{
		{SkarbonkaID: "pot", From: "2026-01", Until: "2026-04", HoldingIDs: []string{"bank"}},
		{SkarbonkaID: "pot", From: "2026-04", Until: "9999-13", HoldingIDs: []string{"bank", "other"}},
		{SkarbonkaID: "past", From: "2026-01", Until: "2026-03", HoldingIDs: []string{"bank"}},
	}
	items := domain.SaldaItems{salda("bank", domain.Account, "2026-01"), salda("pot", domain.Skarbonka, "2026-01"),
		salda("past", domain.Skarbonka, "2026-01"), salda("unused", domain.Cash, "2026-02"), salda("later", domain.Cash, "2026-02"), retiredItem(salda("gone", domain.Cash, "2026-01"), "2026-03")}
	transactions := domain.Transactions{
		contributed("bank", "2026-05-31", 1), contributed("bank", "2026-06-30", 1), contributed("bank", "2026-01-31", 1),
		opening("bank", "2026-01-01", 5), moved("late", "bank", "2026-07-01", 1), moved("later", "bank", "2026-08-01", 1),
		opening("unused", "2026-02-01", 700), opening("gone", "2026-01-01", 0), moved("spent", "gone", "2026-02-01", 1), moved("back", "gone", "2026-02-02", -1),
		opening("past", "2026-01-01", 5), moved("emptied", "past", "2026-04-01", -5),
	}
	finished := domain.FinishedMonths{"2026-02", "2026-03", "2026-04"}

	retire := func(id, month string, finished ...string) error {
		return refusal(items.Retire(id, month, transactions, periods, entries, finished))
	}
	requireEqual(t, retire("bank", "2026-03", finished...), error(domain.ItemInUse{Blockers: []domain.RetirementBlocker{
		{Kind: domain.BlockedByBalance, Month: "2026-02"},
		{Kind: domain.BlockedByLink, Name: "Entry in-force", Month: "2026-03"},
		{Kind: domain.BlockedByLink, Name: "Entry later", Month: "2026-06"},
		{Kind: domain.BlockedByLink, Name: "Entry mapped", Month: "2026-04"},
		{Kind: domain.BlockedByFinishedMonth, Month: "2026-04"},
		{Kind: domain.BlockedByContribution, Month: "2026-05"},
		{Kind: domain.BlockedBySkarbonka, Name: "Item pot", Month: "2026-03"},
		{Kind: domain.BlockedByTransaction, Month: "2026-07"},
	}}))
	requireRefusals(t, map[string]struct{ got, want error }{
		"with only an opening one":      {retire("unused", "2026-02"), nil},
		"again":                         {retire("gone", "2026-03", finished...), nil},
		"again, from a later month":     {retire("gone", "2026-05", finished...), domain.ErrItemRetire},
		"before it is active":           {retire("later", "2026-01"), domain.ErrItemRetire},
		"unknown, with months finished": {retire("nope", "2026-01", finished...), domain.ErrItemRetire},
		"once its balance is zero":      {retire("past", "2026-05"), nil},
	})
	requireEqual(t, retire("past", "2026-04"), error(domain.ItemInUse{Blockers: []domain.RetirementBlocker{
		{Kind: domain.BlockedByBalance, Month: "2026-03"}, {Kind: domain.BlockedByTransaction, Month: "2026-04"},
	}}))
}

func TestAnUnusedOpeningTransactionGoesWithItsItemOnlyFromItsMonth(t *testing.T) {
	items := domain.SaldaItems{salda("typo", domain.Cash, "2026-01"), salda("empty", domain.Cash, "2026-01")}
	transactions := domain.Transactions{opening("typo", "2026-02-01", 700), opening("empty", "2026-02-01", 0)}
	blocked := func(kind domain.RetirementBlockerKind, month string) error {
		return domain.ItemInUse{Blockers: []domain.RetirementBlocker{{Kind: kind, Month: month}}}
	}
	for name, tt := range map[string]struct {
		id, month string
		opening   *string
		want      error
	}{
		"from its month":                    {"typo", "2026-02", new("typo-opening"), nil},
		"from a later one":                  {"typo", "2026-03", nil, blocked(domain.BlockedByBalance, "2026-02")},
		"from a later one, with no balance": {"empty", "2026-03", nil, nil},
		"from an earlier one":               {"typo", "2026-01", nil, blocked(domain.BlockedByTransaction, "2026-02")},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := items.Retire(tt.id, tt.month, transactions, nil, nil, nil)
			requireEqual(t, err, tt.want)
			requireEqual(t, got, tt.opening)
		})
	}
}

func TestOnlyAnActiveItemIsInAMonth(t *testing.T) {
	items := domain.SaldaItems{retiredItem(salda("home", domain.Asset, "2026-02"), "2026-04")}
	requireRefusals(t, map[string]struct{ got, want error }{
		"active":  {refusal(items.ActiveIn("home", "2026-03")), nil},
		"not yet": {refusal(items.ActiveIn("home", "2026-01")), domain.ErrItemInactive},
		"retired": {refusal(items.ActiveIn("home", "2026-04")), domain.ErrItemInactive},
		"unknown": {refusal(items.ActiveIn("nope", "2026-03")), domain.ErrItemInactive},
	})
}
