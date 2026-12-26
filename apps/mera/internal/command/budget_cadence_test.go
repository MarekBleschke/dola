package command_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
)

type cadenceEntryResponse struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"`
	Cadence        string  `json:"cadence"`
	Payday         *string `json:"payday"`
	PaydaysInMonth *int    `json:"paydaysInMonth"`
	Default        *int64  `json:"defaultAmountGrosz"`
	MonthlyDefault *int64  `json:"monthlyDefaultGrosz"`
	Planned        *int64  `json:"plannedAmountGrosz"`
}

func readCadenceEntry(t *testing.T, server http.Handler, month, id string) cadenceEntryResponse {
	t.Helper()
	res := request(server, http.MethodGet, "/api/months/"+month+"/budget", "")
	requireStatus(t, res, http.StatusOK)
	var body struct{ Entries []cadenceEntryResponse }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, entry := range body.Entries {
		if entry.ID == id {
			return entry
		}
	}
	t.Fatalf("entry %q missing in %s: %s", id, month, res.Body)
	return cadenceEntryResponse{}
}

// January 2026 has five Saturdays and February 2026 has four.
func TestWeeklyFixedEntryPlansTheRateForEachPaydayInTheMonth(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	requireStatus(t, request(server, http.MethodPut, "/api/months/2026-01/budget/pocket-money",
		`{"name":"Kieszonkowe","kind":"fixed","defaultAmountGrosz":5000,"cadence":"weekly","payday":"saturday"}`),
		http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/months/2026-01/budget/power",
		`{"name":"Prąd","kind":"fixed","defaultAmountGrosz":70000}`), http.StatusNoContent)

	january := readCadenceEntry(t, server, "2026-01", "pocket-money")
	if january.Cadence != "weekly" || january.Payday == nil || *january.Payday != "saturday" ||
		january.PaydaysInMonth == nil || *january.PaydaysInMonth != 5 {
		t.Fatalf("expected a weekly Saturday entry with five paydays: %+v", january)
	}
	expectAmount(t, january.Default, 5000)
	expectAmount(t, january.MonthlyDefault, 25000)
	expectAmount(t, january.Planned, 25000)
	february := readCadenceEntry(t, server, "2026-02", "pocket-money")
	if february.PaydaysInMonth == nil || *february.PaydaysInMonth != 4 {
		t.Fatalf("expected four paydays in February: %+v", february)
	}
	expectAmount(t, february.Planned, 20000)

	power := readCadenceEntry(t, server, "2026-02", "power")
	if power.Cadence != "monthly" || power.Payday != nil || power.PaydaysInMonth != nil {
		t.Fatalf("a fixed entry without a cadence should stay monthly: %+v", power)
	}
	expectAmount(t, power.Planned, 70000)
}

// March 2026 has four Saturdays and five Tuesdays; April 2026 has four Tuesdays.
func TestCadenceChangesApplyFromSelectedMonthAndOverridesReplaceTheMonthTotal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	defer func() { closeDB() }()
	at := func(month string) string { return "/api/months/" + month + "/budget/pocket-money" }
	requireStatus(t, request(server, http.MethodPut, at("2026-01"),
		`{"name":"Kieszonkowe","kind":"fixed","defaultAmountGrosz":20000}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, at("2026-02")+"/rule",
		`{"kind":"fixed","defaultAmountGrosz":5000,"cadence":"weekly","payday":"saturday"}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, at("2026-03")+"/rule",
		`{"kind":"fixed","defaultAmountGrosz":6000,"cadence":"weekly","payday":"tuesday"}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, at("2026-04")+"/planned-amount",
		`{"plannedAmountGrosz":27000}`), http.StatusNoContent)

	closeDB()
	server, closeDB = snapshotServer(t, path)
	if january := readCadenceEntry(t, server, "2026-01", "pocket-money"); january.Cadence != "monthly" {
		t.Fatalf("the earlier month should keep its monthly rule: %+v", january)
	}
	expectAmount(t, readCadenceEntry(t, server, "2026-01", "pocket-money").Planned, 20000)
	expectAmount(t, readCadenceEntry(t, server, "2026-02", "pocket-money").Planned, 20000)
	expectAmount(t, readCadenceEntry(t, server, "2026-03", "pocket-money").Planned, 30000)
	april := readCadenceEntry(t, server, "2026-04", "pocket-money")
	expectAmount(t, april.Default, 6000)
	expectAmount(t, april.MonthlyDefault, 24000)
	expectAmount(t, april.Planned, 27000)
	expectAmount(t, readCadenceEntry(t, server, "2026-05", "pocket-money").Planned, 24000)

	requireStatus(t, request(server, http.MethodPut, at("2026-06")+"/rule",
		`{"kind":"fixed","defaultAmountGrosz":25000}`), http.StatusNoContent)
	june := readCadenceEntry(t, server, "2026-06", "pocket-money")
	if june.Cadence != "monthly" || june.Payday != nil {
		t.Fatalf("switching back to monthly should drop the payday: %+v", june)
	}
	expectAmount(t, june.Planned, 25000)
}

func TestWeeklyCadenceIsRejectedWhereTheDefaultComesFromElsewhere(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	path := "/api/months/2026-01/budget/pocket-money"
	for _, invalid := range []string{
		`{"name":"Kieszonkowe","kind":"fixed","defaultAmountGrosz":5000,"cadence":"weekly"}`,
		`{"name":"Kieszonkowe","kind":"fixed","defaultAmountGrosz":5000,"payday":"saturday"}`,
		`{"name":"Kieszonkowe","kind":"variable","defaultAmountGrosz":null,"cadence":"weekly","payday":"saturday"}`,
		`{"name":"Kieszonkowe","kind":"fixed","defaultAmountGrosz":5000,"cadence":"weekly","payday":"someday"}`,
	} {
		requireStatus(t, request(server, http.MethodPut, path, invalid), http.StatusUnprocessableEntity)
	}
}
