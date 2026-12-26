package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/MarekBleschke/dola/apps/mera/internal/command"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

// serverIn serves a fresh database on a day in the given month.
func serverIn(t *testing.T, year int, month time.Month) http.Handler {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return command.NewServer(nil, db, func() time.Time { return time.Date(year, month, 15, 12, 0, 0, 0, time.Local) })
}

func request(t *testing.T, server http.Handler, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res := httptest.NewRecorder()
	server.ServeHTTP(res, req)
	if res.Code != status {
		t.Fatalf("%s %s: status = %d, want %d: %s", method, path, res.Code, status, res.Body)
	}
	return res
}

func readInto(t *testing.T, server http.Handler, path string, body any) {
	t.Helper()
	res := request(t, server, http.MethodGet, path, "", http.StatusOK)
	if err := json.Unmarshal(res.Body.Bytes(), body); err != nil {
		t.Fatal(err)
	}
}

// What screenshots of every screen need to show, in any month the data is loaded in.
func TestMadeUpDataFillsEveryScreenWhateverTheCurrentMonth(t *testing.T) {
	days := []time.Time{time.Date(2028, time.February, 1, 0, 0, 0, 0, time.UTC)}
	for month := time.January; month <= time.December; month++ {
		days = append(days, time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC))
	}
	for _, day := range days {
		month := day.Format("2006-01")
		t.Run(month, func(t *testing.T) {
			server := serverIn(t, day.Year(), day.Month())
			web := httptest.NewServer(server)
			defer web.Close()
			if err := load(t.Context(), web.URL); err != nil {
				t.Fatal(err)
			}

			finished := day.AddDate(0, -1, 0)
			requireOneFinishedMonth(t, server, day, finished)
			requireMadeUpBudget(t, server, month)
			requireMadeUpBalances(t, server, month)
			requireMadeUpFWN(t, server, day.Year())
			requireMadeUpFWN(t, server, finished.Year())
			requireMadeUpBills(t, server)
		})
	}
}

func requireOneFinishedMonth(t *testing.T, server http.Handler, current, finished time.Time) {
	t.Helper()
	var found []string
	for offset := -13; offset <= 13; offset++ {
		month := current.AddDate(0, offset, 0).Format("2006-01")
		var status struct{ Status string }
		readInto(t, server, "/api/months/"+month+"/status", &status)
		if status.Status == "finished" {
			found = append(found, month)
		}
	}
	if !slices.Equal(found, []string{finished.Format("2006-01")}) {
		t.Errorf("finished months = %v", found)
	}
}

func requireMadeUpBudget(t *testing.T, server http.Handler, month string) {
	t.Helper()
	var budget struct {
		Entries []struct {
			Name, Kind, Type, Cadence string
			Destination               struct{ Name string }
			PlannedOverrideGrosz      *int64
			RecordedAmountGrosz       *int64
		}
	}
	readInto(t, server, "/api/months/"+month+"/budget", &budget)
	seen := map[string]bool{}
	for _, entry := range budget.Entries {
		seen["variable contribution to a long name"] = seen["variable contribution to a long name"] ||
			entry.Kind == "variable" && utf8.RuneCountInString(entry.Destination.Name) >= 60
		seen[entry.Type+" "+entry.Kind] = true
		seen["weekly"] = seen["weekly"] || entry.Cadence == "weekly"
		seen["one-month plan"] = seen["one-month plan"] || entry.PlannedOverrideGrosz != nil
		seen["recorded"] = seen["recorded"] || entry.RecordedAmountGrosz != nil
		seen["missing"] = seen["missing"] || entry.RecordedAmountGrosz == nil
		seen["long name"] = seen["long name"] || utf8.RuneCountInString(entry.Name) >= 60
	}
	requireSeen(t, "Budżet", seen, "income fixed", "expense fixed", "expense variable", "contribution fixed", "variable contribution to a long name",
		"weekly", "one-month plan", "recorded", "missing", "long name")
}

func requireMadeUpBalances(t *testing.T, server http.Handler, month string) {
	t.Helper()
	var balances struct {
		NetWorthGrosz  int64
		MissingItemIDs []string
		Coverage       struct {
			Pending       bool
			ShortageGrosz int64
		}
		Entries []struct {
			Item struct {
				Name, Kind, Note, TargetMonth string
				TargetGrosz                   int64
			}
			SuggestedContributionGrosz int64
			TargetStatus               string
			Transactions               []struct {
				AmountGrosz  int64
				Description  string
				Contribution *struct{}
			}
		}
	}
	readInto(t, server, "/api/months/"+month+"/snapshot", &balances)
	seen := map[string]bool{
		"missing balance":     len(balances.MissingItemIDs) > 0,
		"skarbonka shortfall": !balances.Coverage.Pending && balances.Coverage.ShortageGrosz > 0,
		"large net worth":     balances.NetWorthGrosz > 500_000_00,
	}
	for _, entry := range balances.Entries {
		seen[entry.Item.Kind] = true
		seen["long name"] = seen["long name"] || utf8.RuneCountInString(entry.Item.Name) >= 60
		seen["note"] = seen["note"] || entry.Item.Note != ""
		seen["target to save for"] = seen["target to save for"] ||
			entry.Item.TargetGrosz > 0 && entry.Item.TargetMonth > month && entry.SuggestedContributionGrosz > 0
		seen["target "+entry.TargetStatus] = true
		for _, made := range entry.Transactions {
			seen["contribution"] = seen["contribution"] || made.Contribution != nil
			seen["withdrawal"] = seen["withdrawal"] || made.AmountGrosz < 0
			seen["deposit"] = seen["deposit"] || made.Contribution == nil && made.AmountGrosz > 0
			seen["long description"] = seen["long description"] || utf8.RuneCountInString(made.Description) >= 60
		}
	}
	requireSeen(t, "Salda", seen, "account", "deposit", "fund", "cash", "investment", "asset", "liability",
		"missing balance", "skarbonka shortfall", "large net worth", "contribution", "withdrawal", "deposit", "long description", "long name",
		"note", "target to save for", "target overdue", "target reached")
}

func requireMadeUpFWN(t *testing.T, server http.Handler, year int) {
	t.Helper()
	var plan struct{ RecurringExpenses, OneOffExpenses []struct{ Name string } }
	readInto(t, server, fmt.Sprintf("/api/fwn/%d", year), &plan)
	if len(plan.RecurringExpenses) < 5 || len(plan.OneOffExpenses) < 2 {
		t.Errorf("FWN %d is sparse: %+v", year, plan)
	}
}

func requireMadeUpBills(t *testing.T, server http.Handler) {
	t.Helper()
	var plan struct {
		ManualAmountDueGrosz int64
		Bills                []struct {
			Name           string
			PaymentMethod  string
			ChargeGrosz    *int64
			LinkedItemName *string
			PaymentDay     *int
			Weekly         *struct{}
		}
	}
	readInto(t, server, "/api/bills", &plan)
	seen := map[string]bool{"to pay by hand this month": plan.ManualAmountDueGrosz > 0}
	for _, bill := range plan.Bills {
		seen[bill.PaymentMethod] = true
		seen["not this month"] = seen["not this month"] || bill.ChargeGrosz == nil
		seen["payment day"] = seen["payment day"] || bill.PaymentDay != nil
		seen["weekly"] = seen["weekly"] || bill.Weekly != nil
		seen["linked"] = seen["linked"] || bill.LinkedItemName != nil
		seen["long name"] = seen["long name"] || utf8.RuneCountInString(bill.Name) >= 60
	}
	requireSeen(t, "Opłaty", seen, "manual", "automatic", "to pay by hand this month",
		"not this month", "linked", "long name", "payment day", "weekly")
}

func requireSeen(t *testing.T, screen string, seen map[string]bool, wanted ...string) {
	t.Helper()
	for _, what := range wanted {
		if !seen[what] {
			t.Errorf("%s shows no %s", screen, what)
		}
	}
}

func TestMadeUpDataLoadsOnlyIntoAnEmptyMera(t *testing.T) {
	for name, write := range map[string][3]string{
		"an opłata":      {http.MethodPost, "/api/bills", `{"id":"own","name":"Own","charges":[{"month":1,"amountGrosz":1200}]}`},
		"a balance":      {http.MethodPut, "/api/snapshot-items/own", `{"name":"Own","kind":"cash","activeFrom":"2020-01"}`},
		"a budget entry": {http.MethodPut, "/api/months/2020-01/budget/own", `{"name":"Own","kind":"variable","defaultAmountGrosz":null}`},
		"an FWN expense": {http.MethodPut, "/api/fwn/2026/expenses/own", `{"name":"Own","kind":"one-off","amountGrosz":100}`},
	} {
		t.Run(name, func(t *testing.T) {
			server := serverIn(t, 2026, time.May)
			request(t, server, write[0], write[1], write[2], http.StatusNoContent)
			var writes int
			web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					writes++
				}
				server.ServeHTTP(w, r)
			}))
			defer web.Close()
			if err := load(t.Context(), web.URL); err == nil {
				t.Error("loaded over existing data")
			}
			if writes != 0 {
				t.Errorf("%d writes reached a Mera that holds data", writes)
			}
		})
	}
}
