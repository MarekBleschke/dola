package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

// saving returns a skarbonka that should reach a target amount by a target month, as month
// shows it with these transactions.
func saving(t *testing.T, month string, target domain.Target, isFinished bool, transactions ...domain.Transaction) domain.SnapshotEntry {
	t.Helper()
	first, err := domain.ParseMonth(month)
	requireEqual(t, err, nil)
	return domain.NewSnapshot(first, domain.SnapshotRecords{
		Items:        []domain.Item{{ID: "roof", Kind: domain.Skarbonka, Target: target}},
		Transactions: transactions, IsFinished: isFinished,
	}).Entries[0]
}

func TestTheSuggestedContributionSpreadsWhatIsMissing(t *testing.T) {
	for name, tt := range map[string]struct {
		month, targetMonth string
		start, target      int64
		want               int64
	}{
		// 3 000 zł over December–May.
		"spread":                          {"2026-12", "2027-05", 300000, 600000, 50000},
		"rounded up to whole złoty":       {"2027-03", "2027-05", 0, 10001, 3400},
		"already in whole złoty":          {"2027-03", "2027-05", 0, 30000, 10000},
		"a grosz":                         {"2027-03", "2027-05", 0, 1, 100},
		"over a year":                     {"2027-01", "2028-02", 0, 140000, 10000},
		"the target month":                {"2027-05", "2027-05", 100000, 150001, 50100},
		"the month after, not rounded":    {"2027-06", "2027-05", 100000, 150001, 50001},
		"a year after":                    {"2028-05", "2027-05", 100000, 150001, 50001},
		"reached":                         {"2027-03", "2027-05", 600000, 600000, 0},
		"more than the target":            {"2027-03", "2027-05", 700000, 600000, 0},
		"reached, after the target month": {"2027-06", "2027-05", 700000, 600000, 0},
		"a balance below zero":            {"2027-04", "2027-05", -10000, 30000, 20000},
	} {
		t.Run(name, func(t *testing.T) {
			entry := saving(t, tt.month, domain.Target{AmountGrosz: &tt.target, Month: &tt.targetMonth}, false, opening("roof", "2026-01-01", tt.start))
			requireEqual(t, entry.SuggestedContributionGrosz, &tt.want)
		})
	}
}

func TestTheSuggestedContributionStartsFromTheBalanceBeforeTheMonth(t *testing.T) {
	// 1 000 zł are to be there by the end of this very month, so all that is missing is suggested.
	target := domain.Target{AmountGrosz: grosz(100000), Month: new("2026-06")}
	before, first := opening("roof", "2026-05-01", 40000), opening("roof", "2026-06-10", 30000)
	for name, tt := range map[string]struct {
		transactions domain.Transactions
		want         *int64
	}{
		"last month's balance":      {domain.Transactions{before}, grosz(60000)},
		"a contribution this month": {domain.Transactions{before, contributed("roof", "2026-06-30", 20000)}, grosz(60000)},
		"a withdrawal this month":   {domain.Transactions{before, moved("out", "roof", "2026-06-01", -30000)}, grosz(60000)},
		"a deposit this month":      {domain.Transactions{before, moved("in", "roof", "2026-06-01", 5000)}, grosz(60000)},
		"a deposit last month":      {domain.Transactions{before, moved("in", "roof", "2026-05-31", 5000)}, grosz(55000)},
		"an opening one":            {domain.Transactions{first}, grosz(70000)},
		"an opening one and others": {domain.Transactions{first, contributed("roof", "2026-06-30", 20000), moved("out", "roof", "2026-06-11", -5000)}, grosz(70000)},
		"a contribution before it":  {domain.Transactions{contributed("roof", "2026-05-31", 20000), first}, grosz(50000)},
		"no balance yet":            {domain.Transactions{contributed("roof", "2026-05-31", 20000)}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			requireEqual(t, saving(t, "2026-06", target, false, tt.transactions...).SuggestedContributionGrosz, tt.want)
		})
	}
}

func TestATargetIsReachedOrOverdueByTheBalanceOfTheMonth(t *testing.T) {
	const target = 100000
	due := func(month string) domain.Target { return domain.Target{AmountGrosz: grosz(target), Month: &month} }
	had := func(amount int64) domain.Transaction { return opening("roof", "2026-05-01", amount) }
	in := func(amount int64) domain.Transaction { return moved("in", "roof", "2026-06-02", amount) }
	for name, tt := range map[string]struct {
		target       domain.Target
		transactions domain.Transactions
		want         domain.TargetStatus
	}{
		"below the target":                        {due("2026-06"), domain.Transactions{had(5), in(target - 6)}, ""},
		"reached":                                 {due("2027-01"), domain.Transactions{had(5), in(target - 5)}, domain.TargetReached},
		"carried forward":                         {due("2026-06"), domain.Transactions{had(target)}, domain.TargetReached},
		"reached late":                            {due("2026-05"), domain.Transactions{had(5), in(target)}, domain.TargetReached},
		"late":                                    {due("2026-05"), domain.Transactions{had(5)}, domain.TargetOverdue},
		"spent this month, after a late reach":    {due("2026-05"), domain.Transactions{had(target), in(-1)}, ""},
		"without a balance":                       {due("2026-05"), nil, ""},
		"a target amount without a month":         {domain.Target{AmountGrosz: grosz(target)}, domain.Transactions{had(target)}, domain.TargetReached},
		"a target month without an amount":        {domain.Target{Month: new("2026-05")}, domain.Transactions{had(5)}, ""},
		"a first balance, after the target month": {due("2026-05"), domain.Transactions{opening("roof", "2026-06-01", 5)}, domain.TargetOverdue},
	} {
		t.Run(name, func(t *testing.T) {
			got := saving(t, "2026-06", tt.target, false, tt.transactions...)
			requireEqual(t, got.TargetStatus, tt.want)
			if (tt.target.AmountGrosz == nil || tt.target.Month == nil) && got.SuggestedContributionGrosz != nil {
				t.Errorf("suggests %d without a whole target", *got.SuggestedContributionGrosz)
			}
		})
	}
}

func TestAFinishedMonthHasNoSuggestedContributionAndNoStatus(t *testing.T) {
	for name, amount := range map[string]int64{"reached": 100000, "overdue": 5} {
		got := saving(t, "2026-02", domain.Target{AmountGrosz: grosz(100000), Month: new("2026-01")}, true, opening("roof", "2026-01-01", amount))
		if got.SuggestedContributionGrosz != nil || got.TargetStatus != "" {
			t.Errorf("%s: suggests %v, status %q", name, got.SuggestedContributionGrosz, got.TargetStatus)
		}
	}
}
