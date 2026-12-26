package command_test

import (
	"net/http"
	"path/filepath"
	"testing"
)

const monthlyAmountPath = "/api/months/2026-02/budget/monthly-amount/recorded-amount"

func TestRecordedAmountSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	putNoContent(t, server, monthlyAmountPath, `{"recordedAmountGrosz":123456}`)
	closeDB()

	server, closeDB = snapshotServer(t, path)
	defer closeDB()
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "monthly-amount").Recorded, 123456)
}

func TestRecordedAmountPreservesBlankZeroAndReversals(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	recorded := func() *int64 { return readBudgetEntry(t, server, "2026-02", "monthly-amount").Recorded }

	putNoContent(t, server, monthlyAmountPath, `{"recordedAmountGrosz":0}`)
	expectAmount(t, recorded(), 0)
	putNoContent(t, server, monthlyAmountPath, `{"recordedAmountGrosz":-650}`)

	for _, malformed := range []string{`{"recordedAmountGrosz":1.5}`, `{"recordedAmountGrosz":"bad"}`, `{}`} {
		requireStatus(t, request(server, http.MethodPut, monthlyAmountPath, malformed), http.StatusUnprocessableEntity)
		expectAmount(t, recorded(), -650)
	}

	putNoContent(t, server, monthlyAmountPath, `{"recordedAmountGrosz":null}`)
	if got := recorded(); got != nil {
		t.Errorf("recorded amount = %d, want blank", *got)
	}
}
