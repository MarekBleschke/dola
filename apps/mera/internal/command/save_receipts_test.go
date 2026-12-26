package command_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/command"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

func TestSaveReceiptSurvivesRestartAndKeepsLaterAmount(t *testing.T) {
	const id = "1b67c5b6-6b95-4120-ad2e-580fd1aee4e1"
	const month = "/api/months/2026-02"
	const endpoint = month + "/budget/monthly-amount/recorded-amount"
	path := filepath.Join(t.TempDir(), "mera.db")
	db, _, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := command.NewServer(nil, db, time.Now)
	put := func(path, body string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "http://localhost"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", id)
		res := httptest.NewRecorder()
		app.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("PUT %s returned %d, want %d: %s", path, res.Code, status, res.Body)
		}
	}
	check := func(body string) {
		t.Helper()
		res := request(app, http.MethodGet, "/api/saves/"+id, "")
		if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != body ||
			res.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("save check: status %d, body %s, headers %v", res.Code, res.Body, res.Header())
		}
	}

	put(month+"/budget/missing/recorded-amount", `{"recordedAmountGrosz":12540}`, http.StatusConflict)
	check(`{"applied":false}`)
	put(endpoint, `{"recordedAmountGrosz":12540}`, http.StatusNoContent)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	app = command.NewServer(nil, reopened, time.Now)
	check(`{"applied":true}`)

	requireStatus(t, request(app, http.MethodPut, endpoint, `{"recordedAmountGrosz":9130}`), http.StatusNoContent)
	put(endpoint, `{"recordedAmountGrosz":12540}`, http.StatusNoContent)
	put(endpoint, `{"recordedAmountGrosz":9720}`, http.StatusConflict)
	expectAmount(t, readBudgetEntry(t, app, "2026-02", "monthly-amount").Recorded, 9130)
}
