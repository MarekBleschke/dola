package command_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
)

func snapshotNames(t *testing.T, server http.Handler, month string) map[string]string {
	t.Helper()
	res := request(server, http.MethodGet, "/api/months/"+month+"/snapshot", "")
	requireStatus(t, res, http.StatusOK)
	var body struct {
		Entries []struct {
			Item struct{ ID, Name string }
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, entry := range body.Entries {
		names[entry.Item.ID] = entry.Item.Name
	}
	return names
}

func TestSnapshotItemRenameShowsInEveryMonth(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/bank",
		`{"name":"Bank","kind":"account","activeFrom":"2028-02"}`), http.StatusNoContent)
	rename := `{"name":"  LipaBank  "}`
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/bank/name", rename), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/bank/name", rename), http.StatusNoContent)
	for _, month := range []string{"2028-02", "2028-07"} {
		if got := snapshotNames(t, server, month)["bank"]; got != "LipaBank" {
			t.Fatalf("%s name = %q, want the trimmed new name", month, got)
		}
	}
}

func TestSnapshotItemRenameRejectsEmptyNameAndUnknownItem(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/bank",
		`{"name":"Bank","kind":"account","activeFrom":"2028-02"}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/bank/name", `{"name":"   "}`), http.StatusUnprocessableEntity)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/missing/name", `{"name":"X"}`), http.StatusConflict)
	if got := snapshotNames(t, server, "2028-02")["bank"]; got != "Bank" {
		t.Fatalf("name = %q, want a rejected rename to change nothing", got)
	}
}

func budgetNames(t *testing.T, server http.Handler, month string) map[string]string {
	t.Helper()
	res := request(server, http.MethodGet, "/api/months/"+month+"/budget", "")
	requireStatus(t, res, http.StatusOK)
	var body struct{ Entries []struct{ ID, Name string } }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, entry := range body.Entries {
		names[entry.ID] = entry.Name
	}
	return names
}

func TestBudgetEntryRenameShowsInEveryMonthAndKeepsItsAmounts(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	addOrderedBudgetEntries(t, server, "2028-02", "rent")
	requireStatus(t, request(server, http.MethodPut, "/api/months/2028-02/budget/rent/recorded-amount",
		`{"recordedAmountGrosz":12300}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/budget-entries/rent/name", `{"name":"Czynsz"}`), http.StatusNoContent)
	for _, month := range []string{"2028-02", "2028-09"} {
		if got := budgetNames(t, server, month)["rent"]; got != "Czynsz" {
			t.Fatalf("%s name = %q, want the new name", month, got)
		}
	}
	if got := readBudgetEntry(t, server, "2028-02", "rent").Recorded; got == nil || *got != 12300 {
		t.Fatalf("recorded = %v, want the amount kept after a rename", got)
	}
	requireStatus(t, request(server, http.MethodPut, "/api/budget-entries/rent/name", `{"name":""}`), http.StatusUnprocessableEntity)
	requireStatus(t, request(server, http.MethodPut, "/api/budget-entries/missing/name", `{"name":"X"}`), http.StatusConflict)
}
