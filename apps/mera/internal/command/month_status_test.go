package command_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
)

type monthBlocker struct {
	Kind string
	ID   string
	Name string
}

func TestFinishReportsAllMissingRequirementsTogether(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	const month = "/api/months/2026-02"
	requireStatus(t, request(server, http.MethodPut, month+"/budget/income", `{"name":"Dochody","kind":"fixed","direction":"income","defaultAmountGrosz":100000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, month+"/budget/bills", `{"name":"Rachunki","kind":"variable","defaultAmountGrosz":null}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, month+"/budget/fwn", `{"name":"FWN","kind":"variable","defaultAmountGrosz":null}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/home", `{"name":"Dom","kind":"asset","activeFrom":"2026-02"}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/cash", `{"name":"Gotówka","kind":"cash","activeFrom":"2026-02"}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/future", `{"name":"Nowe konto","kind":"account","activeFrom":"2026-03"}`), http.StatusNoContent)

	leaveWithoutBalance(t, server, "2026-02", "home")
	leaveWithoutBalance(t, server, "2026-02", "cash")

	res := request(server, http.MethodPut, month+"/status", `{"status":"finished"}`)
	requireStatus(t, res, http.StatusConflict)
	var got struct {
		Status   string
		Blockers []monthBlocker
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []monthBlocker{
		{Kind: "budget-amount", ID: "income", Name: "Dochody"},
		{Kind: "budget-amount", ID: "bills", Name: "Rachunki"},
		{Kind: "budget-amount", ID: "fwn", Name: "FWN"},
		{Kind: "missing-balance", ID: "home", Name: "Dom"},
		{Kind: "missing-balance", ID: "cash", Name: "Gotówka"},
	}
	if got.Status != "open" || !slices.Equal(got.Blockers, want) {
		t.Fatalf("finish response = %+v, want open with blockers %+v", got, want)
	}
}

func TestFinishAndReopenPreservesRecordingsAndRechecksCorrections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	const month = "/api/months/2026-02"
	requireStatus(t, request(server, http.MethodPut, month+"/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, month+"/budget/income", `{"name":"Dochody","kind":"variable","direction":"income","defaultAmountGrosz":null}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, month+"/budget/fwn", `{"name":"FWN","kind":"variable","defaultAmountGrosz":null}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, month+"/budget/income/recorded-amount", `{"recordedAmountGrosz":10000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, month+"/budget/fwn/recorded-amount", `{"recordedAmountGrosz":8000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/home", `{"name":"Dom","kind":"asset","activeFrom":"2026-01"}`), http.StatusNoContent)
	setAmount(t, server, "/api/months/2026-01", "home", 100000)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/cash", `{"name":"Gotówka","kind":"cash","activeFrom":"2026-02"}`), http.StatusNoContent)
	setAmount(t, server, month, "cash", 0)

	for range 2 {
		requireMonthStatus(t, request(server, http.MethodPut, month+"/status", `{"status":"finished"}`), "finished")
	}
	closeDB()
	server, closeDB = snapshotServer(t, path)
	defer closeDB()
	requireMonthStatus(t, request(server, http.MethodGet, month+"/status", ""), "finished")
	requireMonthStatus(t, request(server, http.MethodGet, "/api/months/2026-03/status", ""), "open")
	for _, write := range []struct{ path, body string }{
		{"/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":null}`},
		{"/budget/income/recorded-amount", `{"recordedAmountGrosz":12000}`},
		{"/budget/fwn/recorded-amount", `{"recordedAmountGrosz":9000}`},
		{"/budget-suggestions", `{"suggestions":[{"entryId":"income","amountGrosz":10000}]}`},
		{"/snapshot/home/set-amount", `{"transactionId":"new","balanceGrosz":1,"day":"2026-02-01"}`},
	} {
		requireStatus(t, request(server, http.MethodPut, month+write.path, write.body), http.StatusConflict)
	}

	for range 2 {
		requireMonthStatus(t, request(server, http.MethodPut, month+"/status", `{"status":"open"}`), "open")
	}
	requireStatus(t, request(server, http.MethodPut, month+"/budget/income/recorded-amount", `{"recordedAmountGrosz":12000}`), http.StatusNoContent)
	// Another amount changes nothing else, but a cleared one has to be filled in, if only with 0.
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "fwn").Recorded, 8000)
	requireStatus(t, request(server, http.MethodPut, month+"/budget/fwn/recorded-amount", `{"recordedAmountGrosz":null}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, month+"/status", `{"status":"finished"}`), http.StatusConflict)
	requireStatus(t, request(server, http.MethodPut, month+"/budget/fwn/recorded-amount", `{"recordedAmountGrosz":0}`), http.StatusNoContent)
	setAmount(t, server, month, "home", 110000)
	requireMonthStatus(t, request(server, http.MethodPut, month+"/status", `{"status":"finished"}`), "finished")
	if got := readSnapshot(t, server, "2026-02"); !got.Complete || got.NetWorthGrosz != 110000 {
		t.Fatalf("snapshot = %+v, want the corrected complete snapshot", got)
	}
}

func requireMonthStatus(t *testing.T, res *httptest.ResponseRecorder, want string) {
	t.Helper()
	requireStatus(t, res, http.StatusOK)
	var got struct{ Status string }
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != want {
		t.Fatalf("month status = %q, want %q", got.Status, want)
	}
}

func TestProspectiveSetupCannotChangeAFinishedMonth(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	const feb = "/api/months/2026-02"
	const mar = "/api/months/2026-03"
	const apr = "/api/months/2026-04"
	const entry = `{"name":"Rachunki","kind":"fixed","defaultAmountGrosz":10000}`
	const item = `{"name":"Dom","kind":"asset","activeFrom":"2026-01"}`
	requireStatus(t, request(server, http.MethodPut, feb+"/budget/bills", entry), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/home", item), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, mar+"/budget/bills/rule", `{"kind":"fixed","defaultAmountGrosz":12000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, mar+"/budget/bills/recorded-amount", `{"recordedAmountGrosz":12000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, mar+"/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`), http.StatusNoContent)
	setAmount(t, server, mar, "home", 100000)
	requireMonthStatus(t, request(server, http.MethodPut, mar+"/status", `{"status":"finished"}`), "finished")

	requireStatus(t, request(server, http.MethodPut, feb+"/budget/bills", entry), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/home", item), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, feb+"/budget/income", `{"name":"Dochody","kind":"variable","defaultAmountGrosz":null}`), http.StatusConflict)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/cash", `{"name":"Gotówka","kind":"cash","activeFrom":"2026-02"}`), http.StatusConflict)
	requireStatus(t, request(server, http.MethodPut, mar+"/budget/bills/rule", `{"kind":"variable","defaultAmountGrosz":null}`), http.StatusConflict)

	requireStatus(t, request(server, http.MethodPut, feb+"/budget/bills/rule", `{"kind":"fixed","defaultAmountGrosz":11000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, apr+"/budget/income", `{"name":"Dochody","kind":"variable","defaultAmountGrosz":null}`), http.StatusNoContent)
	expectAmount(t, readBudgetEntry(t, server, "2026-03", "bills").Planned, 12000)
	requireMonthStatus(t, request(server, http.MethodGet, mar+"/status", ""), "finished")
}
