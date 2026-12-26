package command_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// billsEntry returns the opłaty entry of a month's budget, or nil when it has none.
func billsEntry(t *testing.T, server http.Handler, month string) *billsEntryResponse {
	t.Helper()
	res := request(server, http.MethodGet, "/api/months/"+month+"/budget", "")
	requireStatus(t, res, http.StatusOK)
	var budget struct{ Entries []billsEntryResponse }
	if err := json.Unmarshal(res.Body.Bytes(), &budget); err != nil {
		t.Fatal(err)
	}
	for _, entry := range budget.Entries {
		if entry.FromBills {
			return &entry
		}
	}
	return nil
}

type billsEntryResponse struct {
	ID, Name, Type, Kind string
	FromBills            bool
	PlannedAmountGrosz   *int64
	PlannedOverrideGrosz *int64
	RecordedAmountGrosz  *int64
}

func requireBillsAmount(t *testing.T, server http.Handler, month string, want int64) {
	t.Helper()
	entry := billsEntry(t, server, month)
	if entry == nil || entry.PlannedAmountGrosz == nil || *entry.PlannedAmountGrosz != want {
		t.Fatalf("%s: opłaty entry = %+v, want a plan of %d", month, entry, want)
	}
	if entry.RecordedAmountGrosz == nil || *entry.RecordedAmountGrosz != want {
		t.Fatalf("%s: recorded = %+v, want the plan, %d", month, entry, want)
	}
	// The plan is Opłaty's, in a finished month too, and never one the owner set for the month.
	if entry.PlannedOverrideGrosz != nil {
		t.Fatalf("%s: override = %d, want none", month, *entry.PlannedOverrideGrosz)
	}
}

const billsEntryPath = "/budget/monthly-bills"

func TestBudgetPlansWhatTheBillsChargeInEachMonthFromDecember2026(t *testing.T) {
	server := serverIn(t, 2026, time.December)
	if entry := billsEntry(t, server, "2026-11"); entry != nil {
		t.Fatalf("November has %+v", entry)
	}
	requireBillsAmount(t, server, "2026-12", 0)

	saldaItem(t, server, "bank", `{"name":"Bank","kind":"account","activeFrom":"2026-12"}`)
	saldaItem(t, server, "fund", `{"name":"FWN","kind":"fund","activeFrom":"2026-12","accountId":"bank"}`)
	// One paid from a skarbonka counts like any other.
	addBill(t, server, `{"id":"rent","name":"Czynsz","charges":[{"month":12,"amountGrosz":100},{"month":1,"amountGrosz":200}],"linkedItemId":"bank"}`)
	addBill(t, server, `{"id":"car","name":"OC","charges":[{"month":1,"amountGrosz":5000}],"linkedItemId":"fund"}`)
	requireBillsAmount(t, server, "2026-12", 100)
	requireBillsAmount(t, server, "2027-01", 5200)
	requireBillsAmount(t, server, "2027-02", 0)
	if entry := billsEntry(t, server, "2027-01"); entry.Name != "Opłaty miesięczne" || entry.Type != "expense" || entry.Kind != "fixed" {
		t.Fatalf("entry = %+v", entry)
	}
	requireStatus(t, putBill(server, "rent", `{"name":"Czynsz","charges":[{"month":1,"amountGrosz":300}]}`), http.StatusNoContent)
	requireBillsAmount(t, server, "2026-12", 0)
	requireBillsAmount(t, server, "2027-01", 5300)
}

func TestAFinishedMonthKeepsItsBillsAmountUntilItIsReopened(t *testing.T) {
	server := serverIn(t, 2026, time.December)
	const month = "/api/months/2026-12"
	saldaItem(t, server, "bank", `{"name":"Bank","kind":"account","activeFrom":"2026-12"}`)
	setAmount(t, server, month, "bank", 100000)
	before := request(server, http.MethodGet, month+"/snapshot", "").Body.String()
	addBill(t, server, `{"id":"rent","name":"Czynsz","charges":[{"month":12,"amountGrosz":100}],"linkedItemId":"bank"}`)

	if after := request(server, http.MethodGet, month+"/snapshot", "").Body.String(); after != before {
		t.Fatalf("the opłaty changed Salda:\n%s\n%s", before, after)
	}
	// The entry never waits for an amount.
	requireStatus(t, request(server, http.MethodPut, month+"/status", `{"status":"finished"}`), http.StatusOK)

	requireStatus(t, putBill(server, "rent", `{"name":"Czynsz","charges":[{"month":12,"amountGrosz":900}]}`), http.StatusNoContent)
	requireBillsAmount(t, server, "2026-12", 100)
	requireBillsAmount(t, server, "2027-12", 900)

	requireStatus(t, request(server, http.MethodPut, month+"/status", `{"status":"open"}`), http.StatusOK)
	requireBillsAmount(t, server, "2026-12", 900)
}

func TestTheBillsEntryCanOnlyBeMoved(t *testing.T) {
	server := serverIn(t, 2026, time.December)
	const month = "/api/months/2026-12"
	saldaItem(t, server, "bank", `{"name":"Bank","kind":"account","activeFrom":"2026-12"}`)
	for name, change := range map[string][3]string{
		"rename":      {http.MethodPut, "/api/budget-entries/monthly-bills/name", `{"name":"Inna"}`},
		"retire":      {http.MethodDelete, month + billsEntryPath, ""},
		"override":    {http.MethodPut, month + billsEntryPath + "/planned-amount", `{"plannedAmountGrosz":5}`},
		"rule":        {http.MethodPut, month + billsEntryPath + "/rule", `{"kind":"variable","defaultAmountGrosz":null}`},
		"record":      {http.MethodPut, month + billsEntryPath + "/recorded-amount", `{"recordedAmountGrosz":5}`},
		"confirm":     {http.MethodPut, month + "/budget-suggestions", `{"suggestions":[{"entryId":"monthly-bills","amountGrosz":0}]}`},
		"destination": {http.MethodPut, month + billsEntryPath + "/destination", `{"destinationId":"bank"}`},
	} {
		if res := request(server, change[0], change[1], change[2]); res.Code != http.StatusConflict {
			t.Errorf("%s: status %d, want 409: %s", name, res.Code, res.Body)
		}
	}
	// Nor can an entry of the owner's take its ID.
	requireStatus(t, request(server, http.MethodPut, month+billsEntryPath, `{"name":"X","kind":"variable","defaultAmountGrosz":null}`), http.StatusUnprocessableEntity)
	putNoContent(t, server, "/api/budget-entry-order", `{"entryIds":["monthly-bills","monthly-amount"]}`)
	if entry := billsEntry(t, server, "2026-12"); entry.Name != "Opłaty miesięczne" {
		t.Fatalf("entry = %+v", entry)
	}
	requireBillsAmount(t, server, "2026-12", 0)
}
