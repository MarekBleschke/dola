package command_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSkarbonkiUseLinkedBalancesAndConfirmBudgetContributions(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	const items = "/api/snapshot-items/"
	const jan = "/api/months/2026-01"
	const feb = "/api/months/2026-02"
	const mar = "/api/months/2026-03"
	putNoContent(t, server, items+"account", `{"name":"Konto","kind":"account","activeFrom":"2026-01"}`)
	putNoContent(t, server, items+"deposit", `{"name":"Lokata","kind":"deposit","activeFrom":"2026-01"}`)
	putNoContent(t, server, items+"shared", `{"name":"A Poduszka","kind":"fund","activeFrom":"2026-01","holdingIds":["deposit","account"]}`)
	putNoContent(t, server, items+"holiday", `{"name":"Wakacje","kind":"fund","activeFrom":"2026-01","accountId":"account"}`)
	putNoContent(t, server, items+"house", `{"name":"Dom","kind":"asset","activeFrom":"2026-01"}`)
	setAmount(t, server, jan, "shared", 50000)
	setAmount(t, server, jan, "holiday", 30000)
	setAmount(t, server, jan, "house", 10000000)
	putNoContent(t, server, feb+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null}`)
	putNoContent(t, server, feb+"/budget/savings/destination", `{"destinationId":"shared"}`)
	putNoContent(t, server, feb+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":20000}`)
	setAmount(t, server, feb, "deposit", 70000)
	setAmount(t, server, feb, "account", 30000)

	balanced := readSnapshot(t, server, "2026-02")
	if !balanced.Complete || balanced.NetWorthGrosz != 10100000 || balanced.Coverage == nil || balanced.Coverage.Pending || balanced.Coverage.ShortageGrosz != 0 {
		t.Fatalf("expected covered skarbonki and only holdings in net worth, got %+v", balanced)
	}
	setAmount(t, server, feb, "deposit", 90000)
	setAmount(t, server, feb, "account", 10000)
	short := readSnapshot(t, server, "2026-02")
	if short.Coverage == nil || short.Coverage.ShortageGrosz != 20000 || short.Coverage.UnallocatedGrosz != 20000 {
		t.Fatalf("coverage = %+v, want 20000 missing and 20000 spare", short.Coverage)
	}
	if got, want := fmt.Sprintf("%+v", short.Coverage.Groups), "[{HoldingIDs:[account] SkarbonkaIDs:[holiday] AvailableGrosz:10000 NeededGrosz:30000}"+
		" {HoldingIDs:[deposit] SkarbonkaIDs:[shared] AvailableGrosz:90000 NeededGrosz:70000}]"; got != want {
		t.Fatalf("groups = %s, want %s", got, want)
	}

	finish := func(body string) string {
		t.Helper()
		res := request(server, http.MethodPut, feb+"/status", body)
		requireStatus(t, res, http.StatusConflict)
		var state struct{ CoverageReview *struct{ Token string } }
		if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		if state.CoverageReview == nil || state.CoverageReview.Token == "" {
			t.Fatalf("expected coverage review, got %s", res.Body)
		}
		return state.CoverageReview.Token
	}
	statusWithReview := func(token string) string {
		return fmt.Sprintf(`{"status":"finished","coverageReviewToken":%q}`, token)
	}
	oldToken := finish(`{"status":"finished"}`)
	setAmount(t, server, feb, "account", 12000)
	newToken := finish(statusWithReview(oldToken))
	if oldToken == newToken {
		t.Fatal("changing the linked balance must invalidate the review")
	}
	requireMonthStatus(t, request(server, http.MethodPut, feb+"/status", statusWithReview(newToken)), "finished")
	for _, entry := range readSnapshot(t, server, "2026-02").Entries {
		switch entry.Item.ID {
		case "shared":
			expectAmount(t, entry.AmountGrosz, 70000)
		case "house":
			expectAmount(t, entry.AmountGrosz, 10000000)
		}
	}

	requireStatus(t, request(server, http.MethodPut, feb+"/snapshot/shared/holdings", `{"holdingIds":["account"]}`), http.StatusConflict)
	putNoContent(t, server, mar+"/snapshot/shared/holdings", `{"holdingIds":["account"]}`)
	setAmount(t, server, marPath, "deposit", 0)
	putNoContent(t, server, items+"deposit/retirement", `{"retiredFrom":"2026-04"}`)
	for month, want := range map[string][]string{"2026-02": {"account", "deposit"}, "2026-03": {"account"}} {
		for _, entry := range readSnapshot(t, server, month).Entries {
			if entry.Item.ID == "shared" && !slices.Equal(entry.Item.HoldingIDs, want) {
				t.Fatalf("%s holdings = %v, want %v", month, entry.Item.HoldingIDs, want)
			}
		}
	}

	requireMonthStatus(t, request(server, http.MethodPut, feb+"/status", `{"status":"open"}`), "open")
	putNoContent(t, server, feb+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":15000}`)
	requireBalance(t, server, "2026-02", "shared", 65000)
}

func TestSkarbonkaHoldingsCanDropAnAccount(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	putNoContent(t, server, "/api/snapshot-items/checking", `{"name":"Konto","kind":"account","activeFrom":"2026-01"}`)
	putNoContent(t, server, "/api/snapshot-items/deposit", `{"name":"Lokata","kind":"deposit","activeFrom":"2026-01"}`)
	putNoContent(t, server, "/api/snapshot-items/reserve",
		`{"name":"Rezerwa opłat","kind":"fund","activeFrom":"2026-01","holdingIds":["checking","deposit"]}`)
	putNoContent(t, server, "/api/months/2026-01/snapshot/reserve/holdings", `{"holdingIds":["deposit"]}`)
	for _, entry := range readSnapshot(t, server, "2026-01").Entries {
		if entry.Item.ID == "reserve" && !slices.Equal(entry.Item.HoldingIDs, []string{"deposit"}) {
			t.Fatalf("holdings = %v, want [deposit]", entry.Item.HoldingIDs)
		}
	}
}

// The owner's browser sends back the token it was shown, so its format may not change.
func TestCoverageReviewTokenKeepsItsFormat(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	const items = "/api/snapshot-items/"
	const jan = "/api/months/2026-01"
	putNoContent(t, server, items+"account", `{"name":"Konto","kind":"account","activeFrom":"2026-01"}`)
	putNoContent(t, server, items+"deposit", `{"name":"Lokata","kind":"deposit","activeFrom":"2026-01"}`)
	putNoContent(t, server, items+"shared", `{"name":"Poduszka & <zapas>","kind":"fund","activeFrom":"2026-01","holdingIds":["deposit","account"]}`)
	putNoContent(t, server, items+"holiday", `{"name":"Święta","kind":"fund","activeFrom":"2026-01","accountId":"account"}`)
	for id, amount := range map[string]int64{"account": -500, "deposit": 70000, "shared": 90000, "holiday": 30000} {
		setAmount(t, server, jan, id, amount)
	}
	res := request(server, http.MethodPut, jan+"/status", `{"status":"finished"}`)
	requireStatus(t, res, http.StatusConflict)
	const want = `{"month":"2026-01","status":"open","coverageReview":{"token":"3e1508c6ff926b3e47e50f67c4283c4dbb9bb4597729b96c56f24827d68b322d","shortageGrosz":50000,"affectedNames":["Poduszka & <zapas>","Święta"]}}`
	if got := strings.TrimSpace(res.Body.String()); got != want {
		t.Fatalf("finish response = %s, want %s", got, want)
	}
}
