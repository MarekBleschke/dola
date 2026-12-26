package domain_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

func coverage(entries ...domain.SnapshotEntry) *domain.Coverage {
	return snapshotOf(entries...).Coverage
}

func TestCoverageUsesEachBalanceOnceForItsLinkedSkarbonki(t *testing.T) {
	account := func(amount int64) domain.SnapshotEntry { return item("account", domain.Account, &amount) }
	deposit := func(amount int64) domain.SnapshotEntry { return item("deposit", domain.Deposit, &amount) }
	shared := func(amount int64) domain.SnapshotEntry {
		return item("shared", domain.Skarbonka, &amount, "account", "deposit")
	}
	holiday := func(amount int64) domain.SnapshotEntry {
		return item("holiday", domain.Skarbonka, &amount, "account")
	}
	for name, tt := range map[string]struct {
		entries []domain.SnapshotEntry
		want    domain.Coverage
	}{
		// The shared one has to leave the account to the holiday.
		"covered": {[]domain.SnapshotEntry{account(30000), deposit(70000), shared(70000), holiday(30000)},
			domain.Coverage{Groups: []domain.HoldingGroup{{HoldingIDs: []string{"account", "deposit"}, SkarbonkaIDs: []string{"shared", "holiday"}, AvailableGrosz: 100000, NeededGrosz: 100000}}}},
		"with money left": {[]domain.SnapshotEntry{account(30001), deposit(70000), shared(70000), holiday(30000)},
			domain.Coverage{UnallocatedGrosz: 1, Groups: []domain.HoldingGroup{{HoldingIDs: []string{"account", "deposit"}, SkarbonkaIDs: []string{"shared", "holiday"}, AvailableGrosz: 100001, NeededGrosz: 100000}}}},
		"one short": {[]domain.SnapshotEntry{account(10000), deposit(90000), shared(70000), holiday(30000)},
			domain.Coverage{ShortageGrosz: 20000, UnallocatedGrosz: 20000, AffectedNames: []string{"Item holiday"},
				Groups:      []domain.HoldingGroup{{HoldingIDs: []string{"account"}, SkarbonkaIDs: []string{"holiday"}, AvailableGrosz: 10000, NeededGrosz: 30000}, {HoldingIDs: []string{"deposit"}, SkarbonkaIDs: []string{"shared"}, AvailableGrosz: 90000, NeededGrosz: 70000}},
				ReviewToken: "127930266ee498bcdfe47abaaf413c1913e50a9ea1888a4add3adbe6d830283a"}},
		"both short": {[]domain.SnapshotEntry{account(-500), deposit(70000), shared(90000), holiday(30000)},
			domain.Coverage{ShortageGrosz: 50000, AffectedNames: []string{"Item shared", "Item holiday"},
				Groups:      []domain.HoldingGroup{{HoldingIDs: []string{"account", "deposit"}, SkarbonkaIDs: []string{"shared", "holiday"}, AvailableGrosz: 70000, NeededGrosz: 120000}},
				ReviewToken: "535b361806596020cf4c35b1e0096e6fb307474e191de27ae8a6d51d66c34999"}},
		"a negative skarbonka": {[]domain.SnapshotEntry{account(5), holiday(-100)},
			domain.Coverage{UnallocatedGrosz: 5, Groups: []domain.HoldingGroup{{HoldingIDs: []string{"account"}, AvailableGrosz: 5}}}},
	} {
		t.Run(name, func(t *testing.T) { requireEqual(t, coverage(tt.entries...), &tt.want) })
	}
}

// However the skarbonki are linked, the groups hold each account once and add up to the
// shortage and to what is spare.
func TestCoverageGroupsAddUpToTheShortageAndTheSpareMoney(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		var entries []domain.SnapshotEntry
		accounts := 1 + random.IntN(4)
		for index := range accounts {
			entries = append(entries, item(fmt.Sprint("a", index), domain.Account, grosz(random.Int64N(12)-2)))
		}
		linked := make(map[string]bool)
		for index := range 1 + random.IntN(5) {
			var holdings []string
			for _, at := range random.Perm(accounts)[:1+random.IntN(accounts)] {
				holdings = append(holdings, fmt.Sprint("a", at))
				linked[fmt.Sprint("a", at)] = true
			}
			entries = append(entries, item(fmt.Sprint("s", index), domain.Skarbonka, grosz(random.Int64N(12)-2), holdings...))
		}
		got := coverage(entries...)
		var missing, spare int64
		seen := make(map[string]bool)
		for _, group := range got.Groups {
			missing += max(0, group.NeededGrosz-group.AvailableGrosz)
			spare += max(0, group.AvailableGrosz-group.NeededGrosz)
			for _, id := range group.HoldingIDs {
				if seen[id] {
					t.Fatalf("%s is in two groups: %+v", id, got)
				}
				seen[id] = true
			}
		}
		if missing != got.ShortageGrosz || spare != got.UnallocatedGrosz || len(seen) != len(linked) {
			t.Fatalf("groups add up to %d missing and %d spare on %d of %d accounts: %+v of %+v", missing, spare, len(seen), len(linked), got, entries)
		}
	}
}

func TestCoverageWaitsForEveryAmountItNeeds(t *testing.T) {
	requireEqual(t, coverage(item("a", domain.Account, nil), item("f", domain.Skarbonka, grosz(1))), (*domain.Coverage)(nil))
	for name, entries := range map[string][]domain.SnapshotEntry{
		"skarbonka": {item("a", domain.Account, grosz(1)), item("f", domain.Skarbonka, nil, "a")},
		"account":   {item("a", domain.Account, nil), item("f", domain.Skarbonka, grosz(1), "a")},
		"retired":   {item("f", domain.Skarbonka, grosz(1), "gone")},
	} {
		t.Run(name, func(t *testing.T) { requireEqual(t, coverage(entries...), &domain.Coverage{Pending: true}) })
	}
}

// The token comes from the API test of the original calculation.
func TestReviewTokenKeepsItsFormat(t *testing.T) {
	named := func(name string, entry domain.SnapshotEntry) domain.SnapshotEntry {
		entry.Name = name
		return entry
	}
	got := coverage(
		item("account", domain.Account, grosz(-500)), item("deposit", domain.Deposit, grosz(70000)),
		named("Poduszka & <zapas>", item("shared", domain.Skarbonka, grosz(90000), "account", "deposit")),
		named("Święta", item("holiday", domain.Skarbonka, grosz(30000), "account")))
	requireEqual(t, got.ReviewToken, "3e1508c6ff926b3e47e50f67c4283c4dbb9bb4597729b96c56f24827d68b322d")
}
