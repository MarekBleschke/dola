package command_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
)

// completionResponse is the answer to finishing a month.
type completionResponse struct {
	Status         string
	Blockers       []monthBlocker
	CoverageReview *struct {
		Token         string
		ShortageGrosz int64
	}
	UncheckedBalances []struct{ ID, Name string }
}

func finishAnswer(t *testing.T, res *httptest.ResponseRecorder, status int) completionResponse {
	t.Helper()
	requireStatus(t, res, status)
	var got completionResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func requireChecked(t *testing.T, server http.Handler, month, id string, want bool) {
	t.Helper()
	if got := entryIn(t, server, month, id).Checked; got != want {
		t.Fatalf("%s checked in %s = %v, want %v", id, month, got, want)
	}
}

func TestSettingAnAmountChecksTheBalanceOfItsMonth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	for _, kind := range []string{"account", "deposit", "fund", "cash", "investment", "asset", "liability"} {
		putNoContent(t, server, "/api/snapshot-items/"+kind, `{"name":"X","kind":"`+kind+`","activeFrom":"2026-01","balanceGrosz":1000}`)
		requireChecked(t, server, "2026-01", kind, false)
		// It already has this balance, so nothing is recorded.
		setAmount(t, server, febPath, kind, 1000)
		if got := entryIn(t, server, "2026-02", kind).Transactions; len(got) != 0 {
			t.Fatalf("transactions = %+v, want none", got)
		}
		setAmount(t, server, marPath, kind, 1200)
	}
	closeDB()

	server, closeDB = snapshotServer(t, path)
	defer closeDB()
	for _, kind := range []string{"account", "deposit", "fund", "cash", "investment", "asset", "liability"} {
		for month, want := range map[string]bool{"2026-01": false, "2026-02": true, "2026-03": true, "2026-04": false} {
			requireChecked(t, server, month, kind, want)
		}
	}
	// A refused amount checks nothing.
	requireStatus(t, putAmount(server, aprPath, "liability", -1), http.StatusUnprocessableEntity)
	requireChecked(t, server, "2026-04", "liability", false)
}

func TestABalanceStopsBeingCheckedWhenAnythingChangesIt(t *testing.T) {
	const transactions = "/api/snapshot-items/fwn/transactions/"
	for name, tt := range map[string]struct{ method, path, body string }{
		"a transaction":           {http.MethodPut, transactions + "new", `{"day":"2026-03-02","amountGrosz":5}`},
		"one in an earlier month": {http.MethodPut, transactions + "new", `{"day":"2026-01-02","amountGrosz":5}`},
		"an edit":                 {http.MethodPatch, transactions + "old", `{"amountGrosz":5}`},
		"a move to a later month": {http.MethodPatch, transactions + "old", `{"day":"2026-04-01"}`},
		"a deletion":              {http.MethodDelete, transactions + "old", ""},
		"an earlier set amount":   {http.MethodPut, janPath + "/snapshot/fwn/set-amount", `{"transactionId":"new","balanceGrosz":1,"day":"2026-01-01"}`},
		"a recorded contribution": {http.MethodPut, marPath + "/budget/savings/recorded-amount", `{"recordedAmountGrosz":200}`},
		"one edited in Salda":     {http.MethodPatch, febPath + "/snapshot/fwn/contributions/savings", `{"amountGrosz":200}`},
		"a cleared contribution":  {http.MethodPut, febPath + "/budget/savings/recorded-amount", `{"recordedAmountGrosz":null}`},
		"another item for it":     {http.MethodPut, febPath + "/budget/savings/destination", `{"destinationId":null}`},
	} {
		t.Run(name, func(t *testing.T) {
			server := skarbonkaServer(t)
			putNoContent(t, server, febPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
			putNoContent(t, server, febPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":100}`)
			transact(t, server, "fwn", "old", "2026-02-10", -7)
			setAmount(t, server, marPath, "fwn", 1000)
			requireChecked(t, server, "2026-03", "fwn", true)
			// What leaves the balance as it is, leaves it checked.
			transact(t, server, "fwn", "later", "2026-04-01", 3)
			putNoContent(t, server, "/api/snapshot-items/fwn/name", `{"name":"Fundusz"}`)
			requireStatus(t, request(server, http.MethodPatch, transactions+"old", `{"description":"Auto","day":"2026-01-31"}`), http.StatusNoContent)
			requireChecked(t, server, "2026-03", "fwn", true)

			requireStatus(t, request(server, tt.method, tt.path, tt.body), http.StatusNoContent)
			requireChecked(t, server, "2026-03", "fwn", false)
			setAmount(t, server, marPath, "fwn", 1000)
			requireChecked(t, server, "2026-03", "fwn", true)
		})
	}
}

func TestACorrectedMistakeLeavesTheBalanceChecked(t *testing.T) {
	server := skarbonkaServer(t)
	setAmount(t, server, febPath, "fwn", 1000)
	transact(t, server, "fwn", "typo", "2026-02-02", 5)
	requireChecked(t, server, "2026-02", "fwn", false)
	requireStatus(t, request(server, http.MethodDelete, "/api/snapshot-items/fwn/transactions/typo", ""), http.StatusNoContent)
	requireChecked(t, server, "2026-02", "fwn", true)
}

func TestFinishingListsUncheckedBalancesWithTheShortageAfterTheBlockers(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/bank", `{"name":"Konto","kind":"account","activeFrom":"2026-01","balanceGrosz":300}`)
	putNoContent(t, server, "/api/snapshot-items/wallet", `{"name":"Portfel","kind":"cash","activeFrom":"2026-01"}`)
	putNoContent(t, server, "/api/snapshot-items/home", `{"name":"Dom","kind":"asset","activeFrom":"2026-01"}`)
	putNoContent(t, server, febPath+"/snapshot/fwn/holdings", `{"holdingIds":["bank"]}`)
	putNoContent(t, server, febPath+"/budget/bills", `{"name":"Rachunki","kind":"variable","defaultAmountGrosz":null}`)
	finish := func(more string) *httptest.ResponseRecorder {
		return request(server, http.MethodPut, febPath+"/status", `{"status":"finished"`+more+`}`)
	}
	type balances = []struct{ ID, Name string }

	got := finishAnswer(t, finish(""), http.StatusConflict)
	if len(got.Blockers) != 1 || got.CoverageReview != nil || got.UncheckedBalances != nil {
		t.Fatalf("answer = %+v, want only the missing amount", got)
	}
	putNoContent(t, server, febPath+"/budget/bills/recorded-amount", `{"recordedAmountGrosz":0}`)

	both := finishAnswer(t, finish(""), http.StatusConflict)
	if both.Status != "open" || both.Blockers != nil || both.CoverageReview == nil || both.CoverageReview.ShortageGrosz != 999700 ||
		!reflect.DeepEqual(both.UncheckedBalances, balances{{"bank", "Konto"}, {"wallet", "Portfel"}}) {
		t.Fatalf("answer = %+v, want the shortage and both unchecked balances", both)
	}
	token := `,"coverageReviewToken":"` + both.CoverageReview.Token + `"`
	for _, partial := range []string{token, `,"uncheckedItemIds":["bank","wallet"]`, token + `,"uncheckedItemIds":["wallet"]`} {
		if got := finishAnswer(t, finish(partial), http.StatusConflict); !reflect.DeepEqual(got, both) {
			t.Fatalf("answer to %s = %+v, want %+v", partial, got, both)
		}
	}
	setAmount(t, server, febPath, "wallet", 0)
	if got := finishAnswer(t, finish(token), http.StatusConflict); !reflect.DeepEqual(got.UncheckedBalances, balances{{"bank", "Konto"}}) {
		t.Fatalf("answer = %+v, want only the account unchecked", got)
	}
	if got := finishAnswer(t, finish(token+`,"uncheckedItemIds":["bank"]`), http.StatusOK); got.Status != "finished" || got.UncheckedBalances != nil {
		t.Fatalf("answer = %+v, want it finished", got)
	}

	// A finished month doesn't show it. Reopened, it does again.
	requireChecked(t, server, "2026-02", "wallet", false)
	reopen(t, server, febPath)
	requireChecked(t, server, "2026-02", "wallet", true)
	requireChecked(t, server, "2026-02", "bank", false)
	setAmount(t, server, febPath, "bank", 1000000)
	finishAnswer(t, finish(""), http.StatusOK)
}
