package command_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/command"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

func snapshotServer(t *testing.T, path string) (http.Handler, func()) {
	t.Helper()
	db, _, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return command.NewServer(nil, db, time.Now), func() {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

type snapshotResponse struct {
	Date          string
	Complete      bool
	NetWorthGrosz int64
	Coverage      *struct {
		Pending          bool
		ShortageGrosz    int64
		UnallocatedGrosz int64
		Groups           []struct {
			HoldingIDs, SkarbonkaIDs    []string
			AvailableGrosz, NeededGrosz int64
		}
	}
	MissingItemIDs []string
	Entries        []snapshotEntryResponse
}

type snapshotEntryResponse struct {
	Item struct {
		ID         string
		HoldingIDs []string
	}
	AmountGrosz                *int64
	StartGrosz                 *int64
	Transactions               []transactionResponse
	Checked                    bool
	SuggestedContributionGrosz *int64
	TargetStatus               string
}

func readSnapshot(t *testing.T, server http.Handler, month string) snapshotResponse {
	t.Helper()
	res := request(server, http.MethodGet, "/api/months/"+month+"/snapshot", "")
	requireStatus(t, res, http.StatusOK)
	var snapshot snapshotResponse
	if err := json.Unmarshal(res.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func TestABalanceSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/home", `{"name":"Dom","kind":"asset","activeFrom":"2028-02"}`), http.StatusNoContent)
	setAmount(t, server, "/api/months/2028-02", "home", 12345678)
	closeDB()

	server, closeDB = snapshotServer(t, path)
	defer closeDB()
	got := readSnapshot(t, server, "2028-02")
	if got.Date != "2028-02-29" || !got.Complete || got.NetWorthGrosz != 12345678 ||
		len(got.Entries) != 1 || got.Entries[0].Item.ID != "home" ||
		got.Entries[0].AmountGrosz == nil || *got.Entries[0].AmountGrosz != 12345678 {
		t.Fatalf("snapshot = %+v, want the saved February balance", got)
	}
}

func TestSnapshotSubtotalCountsEachFundOnceAndSubtractsDebt(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	items := []struct{ id, body string }{
		{"account", `{"name":"Konto","kind":"account","activeFrom":"2026-02"}`},
		{"fwn", `{"name":"FWN","kind":"fund","activeFrom":"2026-02","accountId":"account"}`},
		{"fwd", `{"name":"FWD","kind":"fund","activeFrom":"2026-02"}`},
		{"debt", `{"name":"Kredyt","kind":"liability","activeFrom":"2026-02"}`},
		{"usd", `{"name":"Gotówka USD","kind":"cash","activeFrom":"2026-02"}`},
	}
	for _, item := range items {
		t.Run(item.id, func(t *testing.T) {
			requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/"+item.id, item.body), http.StatusNoContent)
		})
	}
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/account/retirement", `{"retiredFrom":"2026-03"}`), http.StatusConflict)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/orphan", `{"name":"Fundusz","kind":"fund","activeFrom":"2026-02","accountId":"unknown"}`), http.StatusConflict)
	leaveWithoutBalance(t, server, "2026-02", "usd")
	for id, amount := range map[string]int64{"account": 100000, "fwn": 40000, "fwd": 50000, "debt": 120000} {
		setAmount(t, server, febPath, id, amount)
	}
	partial := readSnapshot(t, server, "2026-02")
	if partial.Complete || partial.NetWorthGrosz != 30000 ||
		len(partial.MissingItemIDs) != 1 || partial.MissingItemIDs[0] != "usd" {
		t.Fatalf("snapshot = %+v, want 300 PLN subtotal and a missing USD cash balance", partial)
	}
	setAmount(t, server, febPath, "usd", 0)
	complete := readSnapshot(t, server, "2026-02")
	if !complete.Complete || complete.NetWorthGrosz != 30000 || len(complete.MissingItemIDs) != 0 {
		t.Fatalf("snapshot = %+v, want complete net worth after recording zero", complete)
	}
}

func TestADeletedItemStaysInEarlierMonths(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	item := "/api/snapshot-items/account"
	for range 2 {
		putNoContent(t, server, item, `{"name":"Konto","kind":"account","activeFrom":"2026-02","balanceGrosz":10000}`)
	}
	transact(t, server, "account", "emptied", "2026-03-10", -10000)
	for range 2 {
		putNoContent(t, server, item+"/retirement", `{"retiredFrom":"2026-04"}`)
	}
	requireStatus(t, putAmount(server, aprPath, "account", 10000), http.StatusConflict)

	for _, month := range []string{"2026-01", "2026-04"} {
		got := readSnapshot(t, server, month)
		if !got.Complete || len(got.Entries) != 0 {
			t.Fatalf("snapshot %s = %+v, want no active items", month, got)
		}
	}
	got := readSnapshot(t, server, "2026-02")
	if !got.Complete || got.NetWorthGrosz != 10000 || len(got.Entries) != 1 {
		t.Fatalf("February snapshot = %+v, want the retained account", got)
	}
}

func TestRetirementNamesEveryBlocker(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/account",
		`{"name":"Konto","kind":"account","activeFrom":"2026-01"}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/pot",
		`{"name":"Wakacje","kind":"fund","activeFrom":"2026-02","holdingIds":["account"]}`), http.StatusNoContent)

	response := request(server, http.MethodPut, "/api/snapshot-items/account/retirement", `{"retiredFrom":"2026-01"}`)

	requireStatus(t, response, http.StatusConflict)
	for _, want := range []string{
		`{"kind":"skarbonka","name":"Wakacje","month":"2026-02"}`,
	} {
		if !strings.Contains(response.Body.String(), want) {
			t.Errorf("body = %s, want %s", response.Body, want)
		}
	}
}

func TestAMonthShowsItsExcelTotalsAgainOnceNothingElseIsInIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	db, _, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ledger_excel_total_months (month) VALUES ('2026-02')`); err != nil {
		t.Fatal(err)
	}
	closeDatabase(t, db)
	server, closeDB := snapshotServer(t, path)
	defer closeDB()
	february := func() string { return request(server, http.MethodGet, febPath+"/snapshot", "").Body.String() }
	before := february()
	if !strings.Contains(before, `"complete":false`) || !strings.Contains(before, `"historicalTotalsOnly":true`) {
		t.Fatalf("snapshot = %s, want only Excel totals", before)
	}
	putNoContent(t, server, "/api/snapshot-items/typo", `{"name":"Pomyłka","kind":"cash","activeFrom":"2026-02","balanceGrosz":700}`)
	if got := readSnapshot(t, server, "2026-02"); !got.Complete || got.NetWorthGrosz != 700 {
		t.Fatalf("snapshot = %+v, want the new item", got)
	}
	setAmount(t, server, febPath, "typo", 700)
	requireStatus(t, retireItem(server, "typo", "2026-02"), http.StatusNoContent)
	if after := february(); after != before {
		t.Fatalf("snapshot = %s, want %s again", after, before)
	}
}
