package command_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
)

func budgetOrder(t *testing.T, server http.Handler, month string) []string {
	t.Helper()
	res := request(server, http.MethodGet, "/api/months/"+month+"/budget", "")
	requireStatus(t, res, http.StatusOK)
	var body struct{ Entries []budgetEntryResponse }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, entry := range body.Entries {
		ids = append(ids, entry.ID)
	}
	return ids
}

func addOrderedBudgetEntries(t *testing.T, server http.Handler, month string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		requireStatus(t, request(server, http.MethodPut, "/api/months/"+month+"/budget/"+id,
			`{"name":"`+id+`","kind":"fixed","defaultAmountGrosz":10000}`), http.StatusNoContent)
	}
}

func TestBudgetReadListsNewEntriesLast(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	addOrderedBudgetEntries(t, server, "2028-02", "c", "a", "b")
	if got := budgetOrder(t, server, "2028-02"); !slices.Equal(got, []string{"monthly-amount", "monthly-bills", "c", "a", "b"}) {
		t.Fatalf("order = %v, want entries in the order they were added", got)
	}
}

func TestBudgetEntryOrderSurvivesRestartAndKeepsOtherEntriesInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	addOrderedBudgetEntries(t, server, "2028-02", "c", "a", "b", "z")
	order := `{"entryIds":["b","c"]}`
	requireStatus(t, request(server, http.MethodPut, "/api/budget-entry-order", order), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/budget-entry-order", order), http.StatusNoContent)
	closeDB()

	server, closeDB = snapshotServer(t, path)
	defer closeDB()
	if got := budgetOrder(t, server, "2028-05"); !slices.Equal(got, []string{"monthly-amount", "monthly-bills", "b", "a", "c", "z"}) {
		t.Fatalf("order = %v, want b and c swapped around a", got)
	}
	addOrderedBudgetEntries(t, server, "2028-05", "new")
	if got := budgetOrder(t, server, "2028-05"); !slices.Equal(got, []string{"monthly-amount", "monthly-bills", "b", "a", "c", "z", "new"}) {
		t.Fatalf("order = %v, want a new entry last after a reorder", got)
	}
}

func TestBudgetEntryOrderRejectsDuplicateAndUnknownEntries(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	addOrderedBudgetEntries(t, server, "2028-02", "a", "b")
	requireStatus(t, request(server, http.MethodPut, "/api/budget-entry-order", `{"entryIds":["a","a"]}`), http.StatusUnprocessableEntity)
	requireStatus(t, request(server, http.MethodPut, "/api/budget-entry-order", `{"entryIds":["b","missing"]}`), http.StatusConflict)
	if got := budgetOrder(t, server, "2028-02"); !slices.Equal(got, []string{"monthly-amount", "monthly-bills", "a", "b"}) {
		t.Fatalf("order = %v, want a rejected reorder to change nothing", got)
	}
}
