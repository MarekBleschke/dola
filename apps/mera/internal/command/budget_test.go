package command_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

type budgetEntryResponse struct {
	ID          string                    `json:"id"`
	Kind        string                    `json:"kind"`
	Planned     *int64                    `json:"plannedAmountGrosz"`
	Recorded    *int64                    `json:"recordedAmountGrosz"`
	Type        string                    `json:"type"`
	Destination *entryDestinationResponse `json:"destination"`
}

type entryDestinationResponse struct{ ID, Name string }

func readBudgetEntry(t *testing.T, server http.Handler, month, id string) budgetEntryResponse {
	t.Helper()
	res := request(server, http.MethodGet, "/api/months/"+month+"/budget", "")
	requireStatus(t, res, http.StatusOK)
	var body struct{ Entries []budgetEntryResponse }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, entry := range body.Entries {
		if entry.ID == id {
			return entry
		}
	}
	t.Fatalf("entry %q missing in %s: %s", id, month, res.Body)
	return budgetEntryResponse{}
}

func expectAmount(t *testing.T, got *int64, want int64) {
	t.Helper()
	if got == nil {
		t.Fatalf("expected amount %d, got blank", want)
	}
	if *got != want {
		t.Fatalf("expected amount %d, got %d", want, *got)
	}
}

func TestBudgetConfirmsSuggestionsTogetherWithoutOverwritingRecordedAmounts(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	january := "/api/months/2026-01/budget/"
	february := "/api/months/2026-02/budget/"
	suggestions := "/api/months/2026-02/budget-suggestions"
	for _, id := range []string{"rent", "water", "power"} {
		requireStatus(t, request(server, http.MethodPut, january+id,
			`{"name":"Bill","kind":"fixed","defaultAmountGrosz":10000}`), http.StatusNoContent)
	}
	for _, id := range []string{"rent", "water"} {
		requireStatus(t, request(server, http.MethodPut, january+id+"/recorded-amount",
			`{"recordedAmountGrosz":0}`), http.StatusNoContent)
	}
	requireStatus(t, request(server, http.MethodPut, february+"power/recorded-amount",
		`{"recordedAmountGrosz":2500}`), http.StatusNoContent)
	for _, invalid := range []string{
		`{"suggestions":null}`,
		`{"suggestions":[{"entryId":"rent","amountGrosz":null}]}`,
		`{"suggestions":[{"entryId":"rent","amountGrosz":0},{"entryId":"rent","amountGrosz":5}]}`,
	} {
		requireStatus(t, request(server, http.MethodPut, suggestions, invalid), http.StatusUnprocessableEntity)
	}
	requireStatus(t, request(server, http.MethodPut, suggestions,
		`{"suggestions":[{"entryId":"rent","amountGrosz":500},{"entryId":"power","amountGrosz":0}]}`), http.StatusConflict)
	if readBudgetEntry(t, server, "2026-02", "rent").Recorded != nil {
		t.Fatal("a conflicting batch partially recorded its amounts")
	}
	batch := `{"suggestions":[{"entryId":"rent","amountGrosz":500},{"entryId":"water","amountGrosz":0}]}`
	for range 2 {
		requireStatus(t, request(server, http.MethodPut, suggestions, batch), http.StatusNoContent)
	}
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "rent").Recorded, 500)
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "water").Recorded, 0)
	expectAmount(t, readBudgetEntry(t, server, "2026-01", "rent").Recorded, 0)
}

func TestBudgetDefaultsAndTypeChangesApplyFromSelectedMonth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	defer func() { closeDB() }()
	january := "/api/months/2026-01/budget/rent"
	february := "/api/months/2026-02/budget/rent"
	march := "/api/months/2026-03/budget/rent"
	requireStatus(t, request(server, http.MethodPut, january,
		`{"name":"Czynsz","kind":"fixed","defaultAmountGrosz":100000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, january+"/planned-amount",
		`{"plannedAmountGrosz":115000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, january+"/recorded-amount",
		`{"recordedAmountGrosz":120000}`), http.StatusNoContent)
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "rent").Planned, 100000)
	requireStatus(t, request(server, http.MethodPut, february+"/rule",
		`{"kind":"fixed","defaultAmountGrosz":125000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, march+"/rule",
		`{"kind":"variable","defaultAmountGrosz":null}`), http.StatusNoContent)
	blank := readBudgetEntry(t, server, "2026-03", "rent")
	if blank.Kind != "variable" || blank.Planned != nil || blank.Recorded != nil {
		t.Fatalf("manual variable entry should start blank: %+v", blank)
	}
	requireStatus(t, request(server, http.MethodPut, march+"/recorded-amount",
		`{"recordedAmountGrosz":0}`), http.StatusNoContent)

	closeDB()
	server, closeDB = snapshotServer(t, path)
	earlier := readBudgetEntry(t, server, "2026-01", "rent")
	if earlier.Kind != "fixed" {
		t.Fatalf("earlier rule changed: %+v", earlier)
	}
	expectAmount(t, earlier.Planned, 115000)
	expectAmount(t, earlier.Recorded, 120000)
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "rent").Planned, 125000)
	expectAmount(t, readBudgetEntry(t, server, "2026-03", "rent").Recorded, 0)
	if next := readBudgetEntry(t, server, "2026-04", "rent"); next.Kind != "variable" || next.Recorded != nil {
		t.Fatalf("next month should start blank under the variable rule: %+v", next)
	}
}

func TestBudgetRetirementKeepsEarlierRecordingAndRejectsFutureWrites(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	january := "/api/months/2026-01/budget/fees"
	february := "/api/months/2026-02/budget/fees"
	march := "/api/months/2026-03/budget/fees"
	requireStatus(t, request(server, http.MethodPut, january,
		`{"name":"Fees","kind":"variable","defaultAmountGrosz":null}`), http.StatusNoContent)
	for _, path := range []string{january, february, march} {
		requireStatus(t, request(server, http.MethodPut, path+"/recorded-amount",
			`{"recordedAmountGrosz":500}`), http.StatusNoContent)
	}
	requireStatus(t, request(server, http.MethodDelete, february, ""), http.StatusConflict)
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "fees").Recorded, 500)
	requireStatus(t, request(server, http.MethodPut, march+"/recorded-amount",
		`{"recordedAmountGrosz":null}`), http.StatusNoContent)
	for range 2 {
		requireStatus(t, request(server, http.MethodDelete, february, ""), http.StatusNoContent)
	}
	expectAmount(t, readBudgetEntry(t, server, "2026-01", "fees").Recorded, 500)
	requireStatus(t, request(server, http.MethodPut, february+"/recorded-amount",
		`{"recordedAmountGrosz":500}`), http.StatusConflict)
	res := request(server, http.MethodGet, "/api/months/2026-02/budget", "")
	requireStatus(t, res, http.StatusOK)
	var body struct{ Entries []budgetEntryResponse }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, entry := range body.Entries {
		if entry.ID == "fees" {
			t.Fatalf("retired entry still in budget: %s", res.Body)
		}
	}
}

func TestAFreshDatabaseHoldsTheMonthlyAmountEntry(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()

	if entry := readBudgetEntry(t, server, "2026-02", "monthly-amount"); entry.Kind != "variable" || entry.Planned != nil || entry.Recorded != nil {
		t.Fatalf("monthly amount = %+v, want a blank variable entry", entry)
	}
	requireStatus(t, request(server, http.MethodPut, "/api/months/2026-02/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":-450}`), http.StatusNoContent)
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "monthly-amount").Recorded, -450)
}

func TestNoEntryReceivesTheRemainder(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	const budget = "/api/months/2026-02/budget"
	putNoContent(t, server, budget+"/savings", `{"name":"Oszczędności","kind":"variable","defaultAmountGrosz":null}`)
	for path, body := range map[string]string{
		"/rest":         `{"name":"Nadwyżka","kind":"remainder","defaultAmountGrosz":null}`,
		"/savings/rule": `{"kind":"remainder","defaultAmountGrosz":null}`,
	} {
		requireStatus(t, request(server, http.MethodPut, budget+path, body), http.StatusUnprocessableEntity)
	}
	if savings := readBudgetEntry(t, server, "2026-02", "savings"); savings.Kind != "variable" || savings.Planned != nil {
		t.Fatalf("entry = %+v, want a variable one without a plan", savings)
	}
	if body := request(server, http.MethodGet, budget, "").Body.String(); strings.Contains(body, `"remainder"`) {
		t.Fatalf("budget = %s, want no remainder", body)
	}
}
