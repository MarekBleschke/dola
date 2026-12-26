package domain_test

import (
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

var february = time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC)

func item(id string, kind domain.ItemKind, amount *int64, holdings ...string) domain.SnapshotEntry {
	return domain.SnapshotEntry{Item: domain.Item{ID: id, Name: "Item " + id, Kind: kind, HoldingIDs: holdings}, AmountGrosz: amount}
}

// recordsOf turns entries with a balance into the items and opening transactions behind them.
func recordsOf(month string, entries ...domain.SnapshotEntry) domain.SnapshotRecords {
	var records domain.SnapshotRecords
	for _, entry := range entries {
		records.Items = append(records.Items, entry.Item)
		if entry.AmountGrosz != nil {
			records.Transactions = append(records.Transactions, opening(entry.ID, month+"-01", *entry.AmountGrosz))
		}
	}
	return records
}

func snapshotOf(entries ...domain.SnapshotEntry) domain.Snapshot {
	return domain.NewSnapshot(february, recordsOf("2026-02", entries...))
}

func TestNetWorthCountsEachAmountOnce(t *testing.T) {
	entries := []domain.SnapshotEntry{
		item("account", domain.Account, grosz(160000)),
		item("debt", domain.Liability, grosz(50000)),
		item("overdraft", domain.Cash, grosz(-1000)),
		// The money of a skarbonka is already in its account.
		item("backed", domain.Skarbonka, grosz(110000), "account"),
		item("unbacked", domain.Skarbonka, grosz(300)),
	}
	got := snapshotOf(entries...)
	requireEqual(t, got.Month, "2026-02")
	requireEqual(t, got.Date, "2026-02-28")
	requireEqual(t, got.NetWorthGrosz, int64(109300))
	if !got.Complete || got.MissingItemIDs != nil || got.OnlyExcelTotals {
		t.Errorf("snapshot = %+v, want it complete", got)
	}

	entries[0].AmountGrosz, entries[3].AmountGrosz = nil, nil
	got = snapshotOf(entries...)
	requireEqual(t, got.NetWorthGrosz, int64(-50700))
	requireEqual(t, got.MissingItemIDs, []string{"account", "backed"})
	requireEqual(t, got.Complete, false)
}

func TestAMonthWithOnlyExcelTotalsShowsNoBalances(t *testing.T) {
	records := recordsOf("2026-01", item("bank", domain.Account, grosz(5)))
	records.OnlyExcelTotals = true
	got := domain.NewSnapshot(february, records)
	requireEqual(t, got.Entries, []domain.SnapshotEntry{item("bank", domain.Account, nil)})
	if !got.OnlyExcelTotals || got.Complete || got.NetWorthGrosz != 0 {
		t.Errorf("snapshot = %+v, want only the totals", got)
	}
}

func TestABalanceIsTheOneBeforePlusTheTransactionsOfTheMonth(t *testing.T) {
	bank := domain.Transactions{
		moved("last", "bank", "2026-02-28", 1), contributed("bank", "2026-02-03", 20), opening("bank", "2025-12-05", 1000),
		moved("first", "bank", "2026-02-03", -300), moved("before", "bank", "2026-01-31", 4000), moved("after", "bank", "2026-03-01", 50000),
	}
	fresh := domain.Transactions{moved("same-day", "fresh", "2026-02-01", -7), contributed("fresh", "2026-01-31", 100), opening("fresh", "2026-02-01", 10)}
	got := domain.NewSnapshot(february, domain.SnapshotRecords{
		Items:        []domain.Item{{ID: "bank", Kind: domain.Account}, {ID: "fresh", Kind: domain.Cash}, {ID: "later", Kind: domain.Cash}, {ID: "none", Kind: domain.Cash}},
		Transactions: append(append(bank, fresh...), opening("later", "2026-03-01", 9), contributed("none", "2026-02-02", 5)),
		FormerNotes:  map[string]string{"none": "Zwrot"},
	})
	requireEqual(t, got.Entries, []domain.SnapshotEntry{
		{Item: domain.Item{ID: "bank", Kind: domain.Account}, AmountGrosz: grosz(4721), StartGrosz: grosz(5000),
			Transactions: domain.Transactions{bank[1], bank[3], bank[0]}},
		// It has no balance before the opening transaction, which comes first.
		{Item: domain.Item{ID: "fresh", Kind: domain.Cash}, AmountGrosz: grosz(103), Transactions: domain.Transactions{fresh[2], fresh[0]}},
		{Item: domain.Item{ID: "later", Kind: domain.Cash}},
		{Item: domain.Item{ID: "none", Kind: domain.Cash}, Transactions: domain.Transactions{contributed("none", "2026-02-02", 5)}, FormerNote: "Zwrot"},
	})
	requireEqual(t, got.MissingItemIDs, []string{"later", "none"})
	requireEqual(t, got.NetWorthGrosz, int64(4824))
}

func TestABalanceIsCheckedWhileItIsTheOneThatWasChecked(t *testing.T) {
	bank := domain.Transactions{opening("bank", "2026-01-01", 1000), moved("salary", "bank", "2026-02-10", 500)}
	for name, tt := range map[string]struct {
		checked      map[string]int64
		transactions domain.Transactions
		want         bool
	}{
		"never":                         {nil, bank, false},
		"as it is":                      {map[string]int64{"bank": 1500}, bank, true},
		"another item":                  {map[string]int64{"other": 1500}, bank, false},
		"changed in the month":          {map[string]int64{"bank": 1500}, append(bank[:2:2], moved("rent", "bank", "2026-02-11", -1)), false},
		"changed in an earlier month":   {map[string]int64{"bank": 1500}, append(bank[:2:2], moved("rent", "bank", "2026-01-31", -1)), false},
		"changed by Budżet":             {map[string]int64{"bank": 1500}, append(bank[:2:2], contributed("bank", "2026-02-28", 7)), false},
		"changed in a later month":      {map[string]int64{"bank": 1500}, append(bank[:2:2], moved("rent", "bank", "2026-03-01", -1)), true},
		"changed and changed back":      {map[string]int64{"bank": 1500}, append(bank[:2:2], moved("a", "bank", "2026-02-11", -1), moved("b", "bank", "2026-02-12", 1)), true},
		"zero, and now without balance": {map[string]int64{"bank": 0}, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			got := domain.NewSnapshot(february, domain.SnapshotRecords{
				Items: []domain.Item{{ID: "bank", Kind: domain.Account}}, Transactions: tt.transactions, CheckedGrosz: tt.checked,
			})
			requireEqual(t, got.Entries[0].IsChecked, tt.want)
		})
	}
}

func TestNewItemIsCheckedAndItsNameTrimmed(t *testing.T) {
	account := "account"
	checked, err := domain.NewItem{Name: " Poduszka ", Kind: domain.Skarbonka, ActiveFrom: "2026-01", HoldingIDs: []string{"deposit", "account"}}.Checked()
	requireEqual(t, err, nil)
	requireEqual(t, checked, domain.NewItem{Name: "Poduszka", Kind: domain.Skarbonka, ActiveFrom: "2026-01", HoldingIDs: []string{"account", "deposit"}})

	requireRefusals(t, map[string]struct{ got, want error }{
		"blank name":          {refusal(domain.NewItem{Name: " ", Kind: domain.Cash, ActiveFrom: "2026-01"}.Checked()), domain.ErrItem},
		"year 0":              {refusal(domain.NewItem{Name: "X", Kind: domain.Cash, ActiveFrom: "0000-01"}.Checked()), domain.ErrItem},
		"backed account":      {refusal(domain.NewItem{Name: "X", Kind: domain.Account, ActiveFrom: "2026-01", AccountID: &account}.Checked()), domain.ErrItem},
		"holdings of a house": {refusal(domain.NewItem{Name: "X", Kind: domain.Asset, ActiveFrom: "2026-01", HoldingIDs: []string{"a"}}.Checked()), domain.ErrItem},
		"account and holdings": {refusal(domain.NewItem{Name: "X", Kind: domain.Skarbonka, ActiveFrom: "2026-01",
			AccountID: &account, HoldingIDs: []string{"a"}}.Checked()), domain.ErrItem},
		"repeated holding": {refusal(domain.NewItem{Name: "X", Kind: domain.Skarbonka, ActiveFrom: "2026-01", HoldingIDs: []string{"a", "a"}}.Checked()), domain.ErrHoldings},
		"no holdings":      {refusal(domain.CheckHoldings(nil)), domain.ErrHoldings},
		"blank holding":    {refusal(domain.CheckHoldings([]string{"a", ""})), domain.ErrHoldings},
	})
}

func TestANewItemStartsWithItsBalance(t *testing.T) {
	loan := domain.NewItem{Name: "Kredyt", Kind: domain.Liability, ActiveFrom: "2026-02", BalanceGrosz: 5}
	requireEqual(t, loan.Opening("first", "loan"),
		domain.Transaction{ID: "first", ItemID: "loan", Day: "2026-02-01", AmountGrosz: 5, IsOpening: true})
	account := loan
	account.Kind, account.BalanceGrosz = domain.Account, -5
	requireEqual(t, refusal(account.Checked()), nil)
	loan.BalanceGrosz = -5
	requireEqual(t, refusal(loan.Checked()), error(domain.ErrLiabilityNegative))
}
