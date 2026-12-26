package command_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/command"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

// captureLog returns what the server logs while the test runs.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logged
}

// A failure of the database is the server's to know about: it is logged with its cause,
// and the response says only what went wrong in general.
func TestAnUnexpectedFailureIsLoggedAndNotAnswered(t *testing.T) {
	const month = "/api/months/2026-02"
	tests := map[string]struct {
		break_ string // a statement that breaks the database, or "" to close it
		method string
		path   string
		body   string
		cause  string
	}{
		"a failed read of the budget":   {"DROP TABLE ledger_budget_amounts", http.MethodGet, month + "/budget", "", "ledger_budget_amounts"},
		"a failed save of the budget":   {"DROP TABLE ledger_budget_amounts", http.MethodPut, month + "/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`, "ledger_budget_amounts"},
		"finishing a month":             {"DROP TABLE ledger_finished_months", http.MethodPut, month + "/status", `{"status":"finished"}`, "ledger_finished_months"},
		"a failed read of the FWN plan": {"DROP TABLE plans_fwn_expenses", http.MethodGet, "/api/fwn/2026", "", "plans_fwn_expenses"},
		"a failed save of the FWN plan": {"DROP TABLE plans_fwn_expenses", http.MethodPut, "/api/fwn/2026/expenses/rent", `{"kind":"recurring","name":"Czynsz","amountGrosz":1000}`, "plans_fwn_expenses"},
		"a failed read of the bills":    {"DROP TABLE plans_bills", http.MethodGet, "/api/bills", "", "plans_bills"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer closeDatabase(t, db)
			server := command.NewServer(nil, db, time.Now)
			if _, err := db.Exec(tt.break_); err != nil {
				t.Fatal(err)
			}
			logged := captureLog(t)

			res := request(server, tt.method, tt.path, tt.body)

			requireStatus(t, res, http.StatusInternalServerError)
			if strings.Contains(res.Body.String(), tt.cause) {
				t.Errorf("the response gives the cause away: %s", res.Body)
			}
			if !strings.Contains(logged.String(), tt.cause) {
				t.Errorf("the cause %q is not logged: %q", tt.cause, logged)
			}
		})
	}
}
