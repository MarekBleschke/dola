package command_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const itemsPath = "/api/snapshot-items/"

// transferServer has made-up items that start in January: two accounts, a debt, a skarbonka
// that the bank backs and one that nothing backs. It is 15 March 2026.
func transferServer(t *testing.T) http.Handler {
	t.Helper()
	server := serverIn(t, 2026, time.March)
	for _, item := range []struct{ id, kind, more string }{
		{"bank", "account", ""}, {"savings", "deposit", ""}, {"loan", "liability", ""},
		{"fwn", "fund", `,"holdingIds":["bank"]`}, {"tin", "fund", ""},
	} {
		putNoContent(t, server, itemsPath+item.id,
			fmt.Sprintf(`{"name":"Item %s","kind":%q,"activeFrom":"2026-01","balanceGrosz":1000%s}`, item.id, item.kind, item.more))
	}
	return server
}

func pairUp(server http.Handler, itemID, id, day string, grosz int64, otherItemID string) *httptest.ResponseRecorder {
	return request(server, http.MethodPut, itemsPath+itemID+"/transactions/"+id,
		fmt.Sprintf(`{"day":%q,"amountGrosz":%d,"description":"Razem","otherItemId":%q}`, day, grosz, otherItemID))
}

// pairedIn returns the only transaction of an item in a month, which has to be of a pair with
// another item.
func pairedIn(t *testing.T, server http.Handler, month, itemID, otherItemID string) transactionResponse {
	t.Helper()
	made := entryIn(t, server, month, itemID).Transactions
	if len(made) != 1 || made[0].Pair == nil || made[0].Pair.ItemID != otherItemID {
		t.Fatalf("%s of %s = %+v, want one transaction with %s", month, itemID, made, otherItemID)
	}
	return made[0]
}

func TestATransferIsOneChangeOfTwoBalances(t *testing.T) {
	for name, tt := range map[string]struct {
		from, to     string
		amount, want int64
	}{
		"between accounts":            {"bank", "savings", -300, 300},
		"to a debt":                   {"bank", "loan", -300, -300},
		"from a debt":                 {"loan", "savings", 300, 300},
		"from a skarbonka of its own": {"tin", "bank", -300, 300},
	} {
		t.Run(name, func(t *testing.T) {
			server := transferServer(t)
			before := readSnapshot(t, server, "2026-02").NetWorthGrosz
			requireStatus(t, pairUp(server, tt.from, "new", "2026-02-10", tt.amount, tt.to), http.StatusNoContent)
			requireBalance(t, server, "2026-02", tt.from, 1000+tt.amount)
			requireBalance(t, server, "2026-02", tt.to, 1000+tt.want)
			if got := readSnapshot(t, server, "2026-02").NetWorthGrosz; got != before {
				t.Fatalf("net worth = %d, want still %d", got, before)
			}
			first, second := pairedIn(t, server, "2026-02", tt.from, tt.to), pairedIn(t, server, "2026-02", tt.to, tt.from)
			if first.Pair.AmountGrosz != tt.want || second.Pair.AmountGrosz != tt.amount || second.Day != "2026-02-10" || second.Description != "Razem" {
				t.Fatalf("pair = %+v and %+v", first, second)
			}
		})
	}
}

func TestAPairIsChangedFromEitherItem(t *testing.T) {
	server := transferServer(t)
	requireStatus(t, pairUp(server, "fwn", "new", "2026-02-10", -300, "bank"), http.StatusNoContent)
	requireBalance(t, server, "2026-02", "fwn", 700)
	requireBalance(t, server, "2026-02", "bank", 700)
	other := itemsPath + "bank/transactions/" + pairedIn(t, server, "2026-02", "bank", "fwn").ID
	requireStatus(t, request(server, http.MethodPatch, other, `{"amountGrosz":-400,"day":"2026-03-02","description":"Rower"}`), http.StatusNoContent)
	for id, otherID := range map[string]string{"fwn": "bank", "bank": "fwn"} {
		requireBalance(t, server, "2026-02", id, 1000)
		requireBalance(t, server, "2026-03", id, 600)
		if made := pairedIn(t, server, "2026-03", id, otherID); made.Day != "2026-03-02" || made.Description != "Rower" {
			t.Fatalf("%s = %+v, want it edited", id, made)
		}
	}
	requireStatus(t, request(server, http.MethodDelete, other, ""), http.StatusNoContent)
	for _, id := range []string{"fwn", "bank"} {
		requireBalance(t, server, "2026-03", id, 1000)
	}
	requireStatus(t, request(server, http.MethodDelete, itemsPath+"fwn/transactions/new", ""), http.StatusConflict)
}

func TestARefusedPairChangesNeitherItem(t *testing.T) {
	server := transferServer(t)
	requireStatus(t, pairUp(server, "bank", "repaid", "2026-02-10", -300, "loan"), http.StatusNoContent)
	transact(t, server, "loan", "rest", "2026-03-01", -700)
	before := request(server, http.MethodGet, marPath+"/snapshot", "").Body.String()
	requireStatus(t, pairUp(server, "bank", "new", "2026-02-10", -1, "bank"), http.StatusUnprocessableEntity)
	for _, tt := range [][2]string{{"fwn", "savings"}, {"fwn", "loan"}, {"fwn", "tin"}, {"bank", "fwn"}, {"bank", "nope"}} {
		requireRefused(t, pairUp(server, tt[0], "new", "2026-02-10", -1, tt[1]), "pair-not-allowed", "2026-02")
	}
	const belowZero = `"value":{"reason":"debt-below-zero","month":"2026-03","item":"Item loan"}`
	for _, res := range []*httptest.ResponseRecorder{
		pairUp(server, "bank", "new", "2026-02-10", -1, "loan"),
		request(server, http.MethodPatch, itemsPath+"bank/transactions/repaid", `{"amountGrosz":-301}`),
	} {
		requireStatus(t, res, http.StatusConflict)
		if !strings.Contains(res.Body.String(), belowZero) {
			t.Fatalf("body = %s, want %s", res.Body, belowZero)
		}
	}
	if after := request(server, http.MethodGet, marPath+"/snapshot", "").Body.String(); after != before {
		t.Fatalf("a refusal changed %s to %s", before, after)
	}
}

func TestARepeatedPairSaveAppliesOnce(t *testing.T) {
	server := transferServer(t)
	send := func(method, saveID, body string) {
		t.Helper()
		req := httptest.NewRequest(method, "http://localhost"+itemsPath+"bank/transactions/new", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", saveID+"b67c5b6-6b95-4120-ad2e-580fd1aee4e1")
		res := httptest.NewRecorder()
		server.ServeHTTP(res, req)
		requireStatus(t, res, http.StatusNoContent)
	}
	add := func(saveID string) {
		send(http.MethodPut, saveID, `{"day":"2026-02-01","amountGrosz":-100,"otherItemId":"savings"}`)
	}
	requireBoth := func(bank, savings int64) {
		t.Helper()
		requireBalance(t, server, "2026-02", "bank", bank)
		requireBalance(t, server, "2026-02", "savings", savings)
	}
	add("1")
	add("1")
	// Its ID keeps it from being added twice under another key too.
	add("2")
	requireBoth(900, 1100)
	for range 2 {
		send(http.MethodPatch, "3", `{"amountGrosz":-200}`)
	}
	requireBoth(800, 1200)
	for range 2 {
		send(http.MethodDelete, "4", "")
	}
	add("1")
	requireBoth(1000, 1000)
}
