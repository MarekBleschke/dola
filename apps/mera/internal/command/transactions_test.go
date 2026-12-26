package command_test

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/command"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

const (
	janPath = "/api/months/2026-01"
	febPath = "/api/months/2026-02"
	marPath = "/api/months/2026-03"
	aprPath = "/api/months/2026-04"
)

type transactionResponse struct {
	ID           string
	Day          string
	AmountGrosz  int64
	Description  string
	IsOpening    bool
	Contribution *struct{ EntryID, EntryName string }
	Pair         *struct {
		ItemID      string
		AmountGrosz int64
	}
}

func entryIn(t *testing.T, server http.Handler, month, id string) snapshotEntryResponse {
	t.Helper()
	for _, entry := range readSnapshot(t, server, month).Entries {
		if entry.Item.ID == id {
			return entry
		}
	}
	t.Fatalf("no snapshot item %s in %s", id, month)
	return snapshotEntryResponse{}
}

// skarbonkaServer has the skarbonka FWN, which starts with 10 000 zł in January. It is
// 15 March 2026.
func skarbonkaServer(t *testing.T) http.Handler {
	t.Helper()
	server := serverIn(t, 2026, time.March)
	putNoContent(t, server, "/api/snapshot-items/fwn", `{"name":"FWN","kind":"fund","activeFrom":"2026-01","balanceGrosz":1000000}`)
	return server
}

// setAmount sets an item's balance in the month of a path, on its first day.
func setAmount(t *testing.T, server http.Handler, month, id string, grosz int64) {
	t.Helper()
	requireStatus(t, putAmount(server, month, id, grosz), http.StatusNoContent)
}

func putAmount(server http.Handler, month, id string, grosz int64) *httptest.ResponseRecorder {
	return request(server, http.MethodPut, month+"/snapshot/"+id+"/set-amount", fmt.Sprintf(
		`{"transactionId":%q,"balanceGrosz":%d,"day":"%s-01"}`, rand.Text(), grosz, strings.TrimPrefix(month, "/api/months/")))
}

// leaveWithoutBalance deletes an item's opening transaction, which is all it has.
func leaveWithoutBalance(t *testing.T, server http.Handler, month, id string) {
	t.Helper()
	opening := entryIn(t, server, month, id).Transactions[0]
	requireStatus(t, request(server, http.MethodDelete, "/api/snapshot-items/"+id+"/transactions/"+opening.ID, ""), http.StatusNoContent)
}

func transact(t *testing.T, server http.Handler, itemID, id, day string, grosz int64) {
	t.Helper()
	putNoContent(t, server, "/api/snapshot-items/"+itemID+"/transactions/"+id, fmt.Sprintf(`{"day":%q,"amountGrosz":%d}`, day, grosz))
}

func requireBalance(t *testing.T, server http.Handler, month, id string, want int64) {
	t.Helper()
	if got := entryIn(t, server, month, id).AmountGrosz; got == nil || *got != want {
		t.Fatalf("balance of %s in %s = %v, want %d", id, month, got, want)
	}
}

func requireRefused(t *testing.T, res *httptest.ResponseRecorder, reason, month string) {
	t.Helper()
	requireStatus(t, res, http.StatusConflict)
	want := `"value":{"reason":"` + reason + `"`
	if month != "" {
		want += `,"month":"` + month + `"`
	}
	if !strings.Contains(res.Body.String(), want+"}") {
		t.Fatalf("body = %s, want %s}", res.Body, want)
	}
}

func finishWithoutBudget(t *testing.T, server http.Handler, month string) {
	t.Helper()
	putNoContent(t, server, month+"/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`)
	requireMonthStatus(t, request(server, http.MethodPut, month+"/status", `{"status":"finished"}`), "finished")
}

func reopen(t *testing.T, server http.Handler, month string) {
	t.Helper()
	requireMonthStatus(t, request(server, http.MethodPut, month+"/status", `{"status":"open"}`), "open")
}

func TestABalanceIsTheSumOfItsTransactions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	for _, kind := range []string{"account", "deposit", "cash", "fund", "investment", "asset"} {
		putNoContent(t, server, "/api/snapshot-items/"+kind, `{"name":"X","kind":"`+kind+`","activeFrom":"2026-01","balanceGrosz":1000}`)
		putNoContent(t, server, "/api/snapshot-items/"+kind+"/transactions/"+kind+"-in", `{"day":"2026-02-20","amountGrosz":500,"description":"  Premia "}`)
		transact(t, server, kind, kind+"-out", "2026-02-03", -1700)
	}
	closeDB()

	server, closeDB = snapshotServer(t, path)
	defer closeDB()
	for _, kind := range []string{"account", "deposit", "cash", "fund", "investment", "asset"} {
		requireBalance(t, server, "2026-01", kind, 1000)
		requireBalance(t, server, "2026-02", kind, -200)
		february := entryIn(t, server, "2026-02", kind)
		expectAmount(t, february.StartGrosz, 1000)
		want := []transactionResponse{
			{ID: kind + "-out", Day: "2026-02-03", AmountGrosz: -1700},
			{ID: kind + "-in", Day: "2026-02-20", AmountGrosz: 500, Description: "Premia"},
		}
		if !slices.Equal(february.Transactions, want) {
			t.Fatalf("February of %s = %+v, want %+v", kind, february.Transactions, want)
		}
		requireBalance(t, server, "2026-07", kind, -200)
	}
}

func TestANewItemHasAnOpeningTransaction(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/wallet", `{"name":"Portfel","kind":"cash","activeFrom":"2026-02"}`)
	for id, want := range map[string]transactionResponse{
		"fwn": {Day: "2026-01-01", AmountGrosz: 1000000, IsOpening: true}, "wallet": {Day: "2026-02-01", IsOpening: true},
	} {
		entry := entryIn(t, server, want.Day[:7], id)
		if len(entry.Transactions) != 1 || entry.StartGrosz != nil {
			t.Fatalf("%s = %+v, want only an opening transaction", id, entry)
		}
		want.ID = entry.Transactions[0].ID
		if entry.Transactions[0] != want {
			t.Fatalf("opening transaction = %+v, want %+v", entry.Transactions[0], want)
		}
	}
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/loan",
		`{"name":"Kredyt","kind":"liability","activeFrom":"2026-02","balanceGrosz":-1}`), http.StatusUnprocessableEntity)
}

func TestSettingAnAmountRecordsWhatIsMissing(t *testing.T) {
	server := skarbonkaServer(t)
	set := func(id, day string, grosz int64) {
		t.Helper()
		putNoContent(t, server, marPath+"/snapshot/fwn/set-amount",
			fmt.Sprintf(`{"transactionId":%q,"balanceGrosz":%d,"day":%q,"description":"Wyciąg"}`, id, grosz, day))
	}
	transact(t, server, "fwn", "later", "2026-04-01", 7)
	set("found", "2026-03-15", 1000500)
	set("same", "2026-03-15", 1000500)
	set("late", "2026-02-10", 1000400)
	requireBalance(t, server, "2026-02", "fwn", 999900)
	requireBalance(t, server, "2026-03", "fwn", 1000400)
	requireBalance(t, server, "2026-04", "fwn", 1000407)
	if got := entryIn(t, server, "2026-03", "fwn").Transactions; !slices.Equal(got, []transactionResponse{
		{ID: "found", Day: "2026-03-15", AmountGrosz: 500, Description: "Wyciąg"}}) {
		t.Fatalf("March = %+v, want one transaction", got)
	}
	// The difference is an ordinary transaction: it stays what it was when others change.
	transact(t, server, "fwn", "forgotten", "2026-01-31", 1000)
	requireBalance(t, server, "2026-03", "fwn", 1001400)
}

func TestTransactionsAreEditedMovedAndDeleted(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/fwn/transactions/repair", `{"day":"2026-02-10","amountGrosz":-150000,"description":"Auto"}`)
	const repair = "/api/snapshot-items/fwn/transactions/repair"
	want := transactionResponse{ID: "repair", Day: "2026-02-10", AmountGrosz: -150000, Description: "Auto"}
	for _, step := range []struct {
		edit   string
		change func()
	}{
		{`{"amountGrosz":-100000}`, func() { want.AmountGrosz = -100000 }},
		{`{"description":" Rower "}`, func() { want.Description = "Rower" }},
		{`{"day":"2026-03-31"}`, func() { want.Day = "2026-03-31" }},
		{`{"description":""}`, func() { want.Description = "" }},
		{`{}`, func() {}},
	} {
		requireStatus(t, request(server, http.MethodPatch, repair, step.edit), http.StatusNoContent)
		step.change()
		if got := entryIn(t, server, want.Day[:7], "fwn").Transactions; !slices.Equal(got, []transactionResponse{want}) {
			t.Fatalf("after %s = %+v, want %+v", step.edit, got, want)
		}
	}
	requireBalance(t, server, "2026-02", "fwn", 1000000)
	requireBalance(t, server, "2026-03", "fwn", 900000)
	requireStatus(t, request(server, http.MethodDelete, repair, ""), http.StatusNoContent)
	requireBalance(t, server, "2026-03", "fwn", 1000000)
	requireStatus(t, request(server, http.MethodDelete, repair, ""), http.StatusConflict)
}

func TestAWrongTransactionIsRefused(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/loan", `{"name":"Kredyt","kind":"liability","activeFrom":"2026-01","balanceGrosz":300}`)
	putNoContent(t, server, "/api/snapshot-items/empty", `{"name":"Portfel","kind":"cash","activeFrom":"2026-01"}`)
	leaveWithoutBalance(t, server, "2026-01", "empty")
	transact(t, server, "loan", "instalment", "2026-03-31", -200)
	before := request(server, http.MethodGet, marPath+"/snapshot", "").Body.String()
	put := func(id, body string) *httptest.ResponseRecorder {
		return request(server, http.MethodPut, "/api/snapshot-items/"+id+"/transactions/new", body)
	}
	for name, body := range map[string]string{
		"zero": `{"day":"2026-02-01","amountGrosz":0}`, "too large": `{"day":"2026-02-01","amountGrosz":-1000000000000}`,
		"no such day": `{"day":"2026-02-30","amountGrosz":1}`, "no day": `{"amountGrosz":1}`,
		"a long description": `{"day":"2026-02-01","amountGrosz":1,"description":"` + strings.Repeat("ż", 501) + `"}`,
	} {
		t.Run(name, func(t *testing.T) { requireStatus(t, put("fwn", body), http.StatusUnprocessableEntity) })
	}
	requireStatus(t, put("missing", `{"day":"2026-02-01","amountGrosz":1}`), http.StatusConflict)
	requireRefused(t, put("loan", `{"day":"2026-02-01","amountGrosz":-101}`), "debt-below-zero", "2026-03")
	requireRefused(t, put("empty", `{"day":"2026-02-01","amountGrosz":1}`), "no-balance", "")
	requireStatus(t, putAmount(server, febPath, "loan", -1), http.StatusUnprocessableEntity)
	requireRefused(t, putAmount(server, febPath, "loan", 100), "debt-below-zero", "2026-03")
	requireRefused(t, request(server, http.MethodPatch, "/api/snapshot-items/loan/transactions/instalment", `{"amountGrosz":-301}`),
		"debt-below-zero", "2026-03")
	requireRefused(t, request(server, http.MethodDelete, "/api/snapshot-items/loan/transactions/"+entryIn(t, server, "2026-01", "loan").Transactions[0].ID, ""),
		"opening-needed", "2026-03")
	if after := request(server, http.MethodGet, marPath+"/snapshot", "").Body.String(); after != before {
		t.Fatalf("a refusal changed %s to %s", before, after)
	}
}

func TestARepeatedTransactionSaveAppliesOnce(t *testing.T) {
	server := skarbonkaServer(t)
	send := func(method, path, saveID, body string) {
		t.Helper()
		req := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", saveID+"b67c5b6-6b95-4120-ad2e-580fd1aee4e1")
		res := httptest.NewRecorder()
		server.ServeHTTP(res, req)
		requireStatus(t, res, http.StatusNoContent)
	}
	const repair = "/api/snapshot-items/fwn/transactions/repair"
	add := func() { send(http.MethodPut, repair, "1", `{"day":"2026-02-01","amountGrosz":-100}`) }
	edit := func() { send(http.MethodPatch, repair, "2", `{"amountGrosz":-200}`) }
	remove := func() { send(http.MethodDelete, repair, "3", "") }
	contribute := func() {
		send(http.MethodPatch, febPath+"/snapshot/fwn/contributions/savings", "5", `{"amountGrosz":3}`)
	}
	set := func() {
		send(http.MethodPut, febPath+"/snapshot/fwn/set-amount", "4", `{"transactionId":"set","balanceGrosz":5,"day":"2026-02-01"}`)
	}
	add()
	edit()
	add()
	requireBalance(t, server, "2026-02", "fwn", 999800)
	// Another device corrects it before the edit is repeated.
	requireStatus(t, request(server, http.MethodPatch, repair, `{"amountGrosz":-300}`), http.StatusNoContent)
	edit()
	requireBalance(t, server, "2026-02", "fwn", 999700)
	remove()
	add()
	remove()
	requireBalance(t, server, "2026-02", "fwn", 1000000)
	set()
	transact(t, server, "fwn", "later", "2026-02-02", 1)
	set()
	requireBalance(t, server, "2026-02", "fwn", 6)

	putNoContent(t, server, febPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	putNoContent(t, server, febPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":1}`)
	contribute()
	requireBalance(t, server, "2026-02", "fwn", 9)
	putNoContent(t, server, febPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":4}`)
	contribute()
	requireBalance(t, server, "2026-02", "fwn", 10)
}

func TestContributionsAreTransactionsThatOnlyTheBudgetAddsAndRemoves(t *testing.T) {
	server := skarbonkaServer(t)
	for month, day := range map[string]string{janPath: "2026-01-31", marPath: "2026-03-15", aprPath: "2026-04-01"} {
		id := "savings-" + day
		putNoContent(t, server, month+"/budget/"+id, `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
		putNoContent(t, server, month+"/budget/"+id+"/recorded-amount", `{"recordedAmountGrosz":100}`)
		putNoContent(t, server, month+"/budget/"+id+"/recorded-amount", `{"recordedAmountGrosz":2500}`)
		got := entryIn(t, server, day[:7], "fwn").Transactions
		made := got[len(got)-1]
		if made.Day != day || made.AmountGrosz != 2500 || made.IsOpening || made.Contribution == nil ||
			made.Contribution.EntryID != id || made.Contribution.EntryName != "Wpłata" {
			t.Fatalf("contribution = %+v, want 25 zł from the budget on %s", made, day)
		}
		for method, body := range map[string]string{http.MethodPatch: `{"amountGrosz":1}`, http.MethodDelete: ""} {
			requireStatus(t, request(server, method, "/api/snapshot-items/fwn/transactions/"+made.ID, body), http.StatusConflict)
		}
	}
	requireBalance(t, server, "2026-04", "fwn", 1007500)
	putNoContent(t, server, janPath+"/budget/savings-2026-01-31/recorded-amount", `{"recordedAmountGrosz":null}`)
	requireBalance(t, server, "2026-04", "fwn", 1005000)
}

// editContribution edits in Salda what an entry contributed to FWN in the month of a path.
func editContribution(server http.Handler, month, entryID, body string) *httptest.ResponseRecorder {
	return request(server, http.MethodPatch, month+"/snapshot/fwn/contributions/"+entryID, body)
}

func TestAContributionIsOneAmountInTheBudgetAndInSalda(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, febPath+"/budget/savings", `{"name":"Wpłata","kind":"fixed","defaultAmountGrosz":3000,"destinationId":"fwn"}`)
	for _, month := range []string{febPath, marPath} {
		putNoContent(t, server, month+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":2500}`)
	}
	requireContribution := func(want transactionResponse) {
		t.Helper()
		got := entryIn(t, server, "2026-02", "fwn").Transactions
		if len(got) != 1 || got[0].Contribution == nil || got[0].Contribution.EntryID != "savings" {
			t.Fatalf("February = %+v, want one contribution", got)
		}
		want.ID, want.Contribution = "savings", got[0].Contribution
		if got[0] != want {
			t.Fatalf("contribution = %+v, want %+v", got[0], want)
		}
	}
	requireRecorded := func(month string, want string) {
		t.Helper()
		body := request(server, http.MethodGet, month+"/budget", "").Body.String()
		if amounts := `"plannedAmountGrosz":3000,"recordedAmountGrosz":` + want + `,`; !strings.Contains(body, amounts) {
			t.Fatalf("budget = %s, want %s", body, amounts)
		}
	}

	requireStatus(t, editContribution(server, febPath, "savings", `{"amountGrosz":2700,"day":"2026-02-10","description":" Po premii "}`), http.StatusNoContent)
	requireContribution(transactionResponse{Day: "2026-02-10", AmountGrosz: 2700, Description: "Po premii"})
	requireRecorded(febPath, "2700")
	requireRecorded(marPath, "2500")
	requireBalance(t, server, "2026-03", "fwn", 1005200)

	// A change in the budget keeps the day and the description.
	putNoContent(t, server, febPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":2600}`)
	requireContribution(transactionResponse{Day: "2026-02-10", AmountGrosz: 2600, Description: "Po premii"})
	// So does what an edit leaves out.
	requireStatus(t, editContribution(server, febPath, "savings", `{"amountGrosz":0}`), http.StatusNoContent)
	requireStatus(t, editContribution(server, febPath, "savings", `{"day":"2026-02-28"}`), http.StatusNoContent)
	requireContribution(transactionResponse{Day: "2026-02-28", Description: "Po premii"})
	requireRecorded(febPath, "0")

	for name, tt := range map[string]struct {
		entryID, body string
		status        int
	}{
		"a later month":        {"savings", `{"day":"2026-03-01"}`, http.StatusUnprocessableEntity},
		"an earlier month":     {"savings", `{"day":"2026-01-31"}`, http.StatusUnprocessableEntity},
		"a long description":   {"savings", `{"description":"` + strings.Repeat("ż", 501) + `"}`, http.StatusUnprocessableEntity},
		"an entry without one": {"monthly-amount", `{"amountGrosz":1}`, http.StatusConflict},
	} {
		t.Run(name, func(t *testing.T) {
			requireStatus(t, editContribution(server, febPath, tt.entryID, tt.body), tt.status)
		})
	}
	requireContribution(transactionResponse{Day: "2026-02-28", Description: "Po premii"})
}

func TestAContributionIsAdjustedWhileOtherAmountsAreBlank(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, febPath+"/budget/income", `{"name":"Dochody","kind":"variable","direction":"income","defaultAmountGrosz":null}`)
	putNoContent(t, server, febPath+"/budget/rest", `{"name":"FWN","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	putNoContent(t, server, febPath+"/budget/rest/recorded-amount", `{"recordedAmountGrosz":20000}`)
	requireBalance(t, server, "2026-02", "fwn", 1020000)

	requireStatus(t, editContribution(server, febPath, "rest", `{"amountGrosz":18000,"description":"Reszta"}`), http.StatusNoContent)
	requireBalance(t, server, "2026-02", "fwn", 1018000)
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "rest").Recorded, 18000)
	if income := readBudgetEntry(t, server, "2026-02", "income"); income.Recorded != nil {
		t.Fatalf("income = %+v, want it blank", income)
	}
}

func TestDestinationChangeMovesOnlyThatMonthsRecordedAmount(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/fwd", `{"name":"FWD","kind":"fund","activeFrom":"2026-01"}`)
	putNoContent(t, server, "/api/snapshot-items/debt", `{"name":"Kredyt","kind":"liability","activeFrom":"2026-01"}`)
	putNoContent(t, server, janPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null}`)
	destination := "/budget/savings/destination"
	putNoContent(t, server, janPath+destination, `{"destinationId":"fwn"}`)
	putNoContent(t, server, janPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":25000}`)
	putNoContent(t, server, febPath+destination, `{"destinationId":"fwd"}`)
	putNoContent(t, server, febPath+"/budget-suggestions", `{"suggestions":[{"entryId":"savings","amountGrosz":22000}]}`)
	putNoContent(t, server, marPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":5000}`)

	// A rejected change moves nothing.
	requireStatus(t, request(server, http.MethodPut, febPath+destination, `{"destinationId":"debt"}`), http.StatusConflict)
	requireBalance(t, server, "2026-02", "fwd", 22000)

	putNoContent(t, server, febPath+destination, `{"destinationId":"fwn"}`)
	requireBalance(t, server, "2026-01", "fwn", 1025000)
	requireBalance(t, server, "2026-02", "fwn", 1047000)
	requireBalance(t, server, "2026-02", "fwd", 0)
	requireBalance(t, server, "2026-03", "fwd", 5000)
	putNoContent(t, server, aprPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":1000}`)
	requireBalance(t, server, "2026-04", "fwn", 1048000)

	putNoContent(t, server, febPath+destination, `{"destinationId":null}`)
	requireBalance(t, server, "2026-02", "fwn", 1025000)
}

func TestTransactionsMoveCoverageAndNothingElse(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/bank", `{"name":"Konto","kind":"account","activeFrom":"2026-01","balanceGrosz":1000000}`)
	putNoContent(t, server, febPath+"/snapshot/fwn/holdings", `{"holdingIds":["bank"]}`)
	putNoContent(t, server, "/api/fwn/2026/expenses/car", `{"kind":"one-off","name":"Auto","amountGrosz":150000}`)
	elsewhere := []string{febPath + "/budget", "/api/fwn/2026", "/api/bills"}
	var before []string
	for _, path := range elsewhere {
		before = append(before, request(server, http.MethodGet, path, "").Body.String())
	}
	transact(t, server, "fwn", "repair", "2026-02-01", -150000)
	snapshot := readSnapshot(t, server, "2026-02")
	if snapshot.Coverage == nil || snapshot.Coverage.UnallocatedGrosz != 150000 || snapshot.Coverage.ShortageGrosz != 0 {
		t.Fatalf("coverage after a withdrawal = %+v, want 150000 spare", snapshot.Coverage)
	}
	if snapshot.NetWorthGrosz != 1000000 {
		t.Fatalf("net worth = %d, want the account's balance", snapshot.NetWorthGrosz)
	}
	transact(t, server, "fwn", "gift", "2026-02-01", 200000)
	if got := readSnapshot(t, server, "2026-02").Coverage; got.ShortageGrosz != 50000 {
		t.Fatalf("coverage after a deposit = %+v, want 50000 short", got)
	}
	requireBalance(t, server, "2026-02", "bank", 1000000)
	for i, path := range elsewhere {
		if got := request(server, http.MethodGet, path, "").Body.String(); got != before[i] {
			t.Errorf("%s changed to %s", path, got)
		}
	}
}

func TestNothingMovesABalanceOfAFinishedMonth(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, janPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	putNoContent(t, server, "/api/snapshot-items/bank", `{"name":"Konto","kind":"account","activeFrom":"2026-01"}`)
	putNoContent(t, server, janPath+"/budget/plain", `{"name":"Zakupy","kind":"variable","defaultAmountGrosz":null}`)
	putNoContent(t, server, janPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":100}`)
	transact(t, server, "fwn", "january", "2026-01-31", 5)
	transact(t, server, "fwn", "april", "2026-04-30", 5)
	for _, month := range []string{febPath, marPath} {
		for _, entry := range []string{"savings", "plain"} {
			putNoContent(t, server, month+"/budget/"+entry+"/recorded-amount", `{"recordedAmountGrosz":1}`)
		}
		setAmount(t, server, month, "bank", 0)
		finishWithoutBudget(t, server, month)
	}
	before := request(server, http.MethodGet, marPath+"/snapshot", "").Body.String()
	const item = "/api/snapshot-items/fwn"
	for name, tt := range map[string]struct{ method, path, body string }{
		"a transaction":               {http.MethodPut, item + "/transactions/new", `{"day":"2026-03-31","amountGrosz":1}`},
		"an earlier one":              {http.MethodPut, item + "/transactions/new", `{"day":"2026-01-31","amountGrosz":1}`},
		"an edit":                     {http.MethodPatch, item + "/transactions/january", `{"amountGrosz":1}`},
		"a move into it":              {http.MethodPatch, item + "/transactions/april", `{"day":"2026-03-31"}`},
		"a move out of it":            {http.MethodPatch, item + "/transactions/january", `{"day":"2026-04-01"}`},
		"a deletion":                  {http.MethodDelete, item + "/transactions/january", ""},
		"a set amount":                {http.MethodPut, janPath + "/snapshot/fwn/set-amount", `{"transactionId":"new","balanceGrosz":1,"day":"2026-01-01"}`},
		"one set on an earlier day":   {http.MethodPut, aprPath + "/snapshot/fwn/set-amount", `{"transactionId":"new","balanceGrosz":1,"day":"2026-03-31"}`},
		"a new item":                  {http.MethodPut, "/api/snapshot-items/new", `{"name":"Nowe","kind":"cash","activeFrom":"2026-01"}`},
		"other holdings":              {http.MethodPut, janPath + "/snapshot/fwn/holdings", `{"holdingIds":["bank"]}`},
		"a contribution":              {http.MethodPut, janPath + "/budget/savings/recorded-amount", `{"recordedAmountGrosz":200}`},
		"a contribution in Salda":     {http.MethodPatch, janPath + "/snapshot/fwn/contributions/savings", `{"amountGrosz":200}`},
		"the day of a contribution":   {http.MethodPatch, marPath + "/snapshot/fwn/contributions/savings", `{"day":"2026-03-02"}`},
		"a cleared contribution":      {http.MethodPut, janPath + "/budget/savings/recorded-amount", `{"recordedAmountGrosz":null}`},
		"another item for it":         {http.MethodPut, janPath + "/budget/savings/destination", `{"destinationId":null}`},
		"another amount in the month": {http.MethodPut, marPath + "/budget/plain/recorded-amount", `{"recordedAmountGrosz":3}`},
	} {
		t.Run(name, func(t *testing.T) {
			requireRefused(t, request(server, tt.method, tt.path, tt.body), "month-finished", "2026-03")
		})
	}
	if after := request(server, http.MethodGet, marPath+"/snapshot", "").Body.String(); after != before {
		t.Fatalf("a refusal changed %s to %s", before, after)
	}
	// What moves no balance only needs its own month to be open, as do later months.
	putNoContent(t, server, janPath+"/budget/plain/recorded-amount", `{"recordedAmountGrosz":200}`)
	transact(t, server, "fwn", "new", "2026-04-01", 1)

	for _, month := range []string{marPath, febPath} {
		reopen(t, server, month)
	}
	putNoContent(t, server, janPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":200}`)
	requireBalance(t, server, "2026-03", "fwn", 1000207)
}

func TestMonthsAreFinishedInOrderAndReopenedFromTheLatest(t *testing.T) {
	server := skarbonkaServer(t)
	finish := func(month string) *httptest.ResponseRecorder {
		putNoContent(t, server, month+"/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`)
		return request(server, http.MethodPut, month+"/status", `{"status":"finished"}`)
	}
	requireBlocked := func(res *httptest.ResponseRecorder, status, want string) {
		t.Helper()
		requireStatus(t, res, http.StatusConflict)
		if body := res.Body.String(); !strings.Contains(body, `"status":"`+status+`","blockers":[`+want+`]`) {
			t.Fatalf("body = %s, want %s with %s", body, status, want)
		}
	}
	requireMonthStatus(t, finish(febPath), "finished")
	requireBlocked(finish(aprPath), "open", `{"kind":"earlier-month-open","id":"2026-03","name":"2026-03"}`)
	requireMonthStatus(t, finish(marPath), "finished")
	requireMonthStatus(t, finish(aprPath), "finished")
	requireBlocked(request(server, http.MethodPut, febPath+"/status", `{"status":"open"}`), "finished",
		`{"kind":"later-month-finished","id":"2026-04","name":"2026-04"}`)
	requireMonthStatus(t, request(server, http.MethodGet, febPath+"/status", ""), "finished")
	for _, month := range []string{aprPath, marPath, febPath} {
		reopen(t, server, month)
	}
}

func TestAnItemIsDeletedOnceItIsEmptyAndNothingFollows(t *testing.T) {
	server := skarbonkaServer(t)
	retire := func(id, month string) *httptest.ResponseRecorder {
		return request(server, http.MethodPut, "/api/snapshot-items/"+id+"/retirement", `{"retiredFrom":"`+month+`"}`)
	}
	requireBlocked := func(res *httptest.ResponseRecorder, blockers ...string) {
		t.Helper()
		requireStatus(t, res, http.StatusConflict)
		for _, want := range blockers {
			if !strings.Contains(res.Body.String(), want) {
				t.Errorf("body = %s, want %s", res.Body, want)
			}
		}
		if got := strings.Count(res.Body.String(), `"kind"`); got != len(blockers) {
			t.Errorf("body = %s, want %d blockers", res.Body, len(blockers))
		}
	}
	transact(t, server, "fwn", "in", "2026-02-01", 5)
	transact(t, server, "fwn", "out", "2026-04-01", -1000005)
	requireBlocked(retire("fwn", "2026-02"), `{"kind":"balance","month":"2026-01"}`, `{"kind":"transaction","month":"2026-02"}`)
	requireBlocked(retire("fwn", "2026-04"), `{"kind":"balance","month":"2026-03"}`, `{"kind":"transaction","month":"2026-04"}`)
	requireStatus(t, retire("fwn", "2026-05"), http.StatusNoContent)
	requireBalance(t, server, "2026-04", "fwn", 0)
	if entries := readSnapshot(t, server, "2026-05").Entries; len(entries) != 0 {
		t.Fatalf("May = %+v, want the deleted item gone", entries)
	}

	// One that has nothing but the balance it started with can go at once.
	putNoContent(t, server, "/api/snapshot-items/typo", `{"name":"Pomyłka","kind":"cash","activeFrom":"2026-03","balanceGrosz":700}`)
	requireStatus(t, retire("typo", "2026-03"), http.StatusNoContent)
	if snapshot := readSnapshot(t, server, "2026-03"); len(snapshot.Entries) != 1 || snapshot.NetWorthGrosz != 1000005 {
		t.Fatalf("March = %+v, want the mistake gone", snapshot)
	}
}

func TestAnItemWithoutABalanceKeepsItsMonthOpen(t *testing.T) {
	server := skarbonkaServer(t)
	leaveWithoutBalance(t, server, "2026-01", "fwn")
	putNoContent(t, server, febPath+"/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`)
	res := request(server, http.MethodPut, febPath+"/status", `{"status":"finished"}`)
	requireStatus(t, res, http.StatusConflict)
	if want := `"blockers":[{"kind":"missing-balance","id":"fwn","name":"FWN"}]`; !strings.Contains(res.Body.String(), want) {
		t.Fatalf("body = %s, want %s", res.Body, want)
	}
	setAmount(t, server, febPath, "fwn", 0)
	if opening := entryIn(t, server, "2026-02", "fwn").Transactions[0]; !opening.IsOpening || opening.AmountGrosz != 0 {
		t.Fatalf("first amount = %+v, want an opening transaction of zero", opening)
	}
	requireMonthStatus(t, request(server, http.MethodPut, febPath+"/status", `{"status":"finished"}`), "finished")
}

func retireItem(server http.Handler, id, month string) *httptest.ResponseRecorder {
	return request(server, http.MethodPut, "/api/snapshot-items/"+id+"/retirement", `{"retiredFrom":"`+month+`"}`)
}

// requireRefusedBy is requireRefused for an item that the refusal has to name.
func requireRefusedBy(t *testing.T, res *httptest.ResponseRecorder, reason, month, item string) {
	t.Helper()
	requireStatus(t, res, http.StatusConflict)
	if want := `"value":{"reason":"` + reason + `","month":"` + month + `","item":"` + item + `"}`; !strings.Contains(res.Body.String(), want) {
		t.Fatalf("body = %s, want %s", res.Body, want)
	}
}

func TestNothingLeavesABalanceInADeletedItem(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/bank", `{"name":"Konto","kind":"account","activeFrom":"2026-01","balanceGrosz":1000}`)
	for _, id := range []string{"savings", "kept"} {
		putNoContent(t, server, febPath+"/budget/"+id, `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
		putNoContent(t, server, marPath+"/budget/"+id+"/destination", `{"destinationId":null}`)
	}
	putNoContent(t, server, febPath+"/budget/kept/recorded-amount", `{"recordedAmountGrosz":30}`)
	transact(t, server, "fwn", "emptied", "2026-02-10", -1000030)
	requireStatus(t, retireItem(server, "fwn", "2026-03"), http.StatusNoContent)
	before := request(server, http.MethodGet, febPath+"/snapshot", "").Body.String()

	const item, budget = "/api/snapshot-items/fwn/transactions/", febPath + "/budget/"
	for name, tt := range map[string]struct{ method, path, body string }{
		"a deposit":      {http.MethodPut, item + "new", `{"day":"2026-02-11","amountGrosz":400}`},
		"an edit":        {http.MethodPatch, item + "emptied", `{"amountGrosz":-1}`},
		"a deletion":     {http.MethodDelete, item + "emptied", ""},
		"a set amount":   {http.MethodPut, febPath + "/snapshot/fwn/set-amount", `{"transactionId":"new","balanceGrosz":400,"day":"2026-02-11"}`},
		"a contribution": {http.MethodPatch, febPath + "/snapshot/fwn/contributions/kept", `{"amountGrosz":31}`},
	} {
		t.Run(name, func(t *testing.T) {
			requireRefused(t, request(server, tt.method, tt.path, tt.body), "deleted-with-balance", "2026-03")
		})
	}
	for name, tt := range map[string]struct{ method, path, body string }{
		"a transfer to it":        {http.MethodPut, "/api/snapshot-items/bank/transactions/new", `{"day":"2026-02-11","amountGrosz":-400,"otherItemId":"fwn"}`},
		"a new contribution":      {http.MethodPut, budget + "savings/recorded-amount", `{"recordedAmountGrosz":400}`},
		"a confirmed suggestion":  {http.MethodPut, febPath + "/budget-suggestions", `{"suggestions":[{"entryId":"savings","amountGrosz":400}]}`},
		"another amount":          {http.MethodPut, budget + "kept/recorded-amount", `{"recordedAmountGrosz":31}`},
		"a cleared one":           {http.MethodPut, budget + "kept/recorded-amount", `{"recordedAmountGrosz":null}`},
		"one that goes elsewhere": {http.MethodPut, budget + "kept/destination", `{"destinationId":"bank"}`},
		"a deleted entry":         {http.MethodDelete, budget + "kept", ""},
	} {
		t.Run(name, func(t *testing.T) {
			requireRefusedBy(t, request(server, tt.method, tt.path, tt.body), "deleted-with-balance", "2026-03", "FWN")
		})
	}
	if after := request(server, http.MethodGet, febPath+"/snapshot", "").Body.String(); after != before {
		t.Fatalf("a refusal changed %s to %s", before, after)
	}
	// What leaves it empty is fine.
	putNoContent(t, server, budget+"kept/recorded-amount", `{"recordedAmountGrosz":30}`)
	requireStatus(t, editContribution(server, febPath, "kept", `{"description":"Ostatnia"}`), http.StatusNoContent)
}

func TestAContributionWaitsForTheOpeningTransaction(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, janPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	putNoContent(t, server, janPath+"/budget/later", `{"name":"Później","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	putNoContent(t, server, janPath+"/budget/plain", `{"name":"Zakupy","kind":"variable","defaultAmountGrosz":null}`)
	putNoContent(t, server, janPath+"/budget/plain/recorded-amount", `{"recordedAmountGrosz":1}`)
	leaveWithoutBalance(t, server, "2026-01", "fwn")
	// Without an opening transaction anywhere it waits for one, and counts in it.
	putNoContent(t, server, janPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":100}`)
	setAmount(t, server, febPath, "fwn", 500)

	const refused = "contribution-before-opening"
	requireRefusedBy(t, request(server, http.MethodPut, janPath+"/budget/later/recorded-amount", `{"recordedAmountGrosz":5}`), refused, "2026-02", "FWN")
	requireRefusedBy(t, request(server, http.MethodPut, janPath+"/budget-suggestions", `{"suggestions":[{"entryId":"later","amountGrosz":5}]}`), refused, "2026-02", "FWN")
	requireRefusedBy(t, request(server, http.MethodPut, janPath+"/budget/plain/destination", `{"destinationId":"fwn"}`), refused, "2026-02", "FWN")
	requireBalance(t, server, "2026-02", "fwn", 500)

	// The one that is there already can still be corrected and removed.
	putNoContent(t, server, janPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":90}`)
	requireBalance(t, server, "2026-02", "fwn", 490)
	putNoContent(t, server, janPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":null}`)
	requireBalance(t, server, "2026-02", "fwn", 400)
	putNoContent(t, server, febPath+"/budget/later/recorded-amount", `{"recordedAmountGrosz":5}`)
	requireBalance(t, server, "2026-02", "fwn", 405)
}

func TestDeletingAnEntryBeforeAFinishedMonthSaysWhichToOpen(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, janPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	for _, month := range []string{janPath, febPath} {
		putNoContent(t, server, month+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":100}`)
	}
	finishWithoutBudget(t, server, febPath)
	remove := func() *httptest.ResponseRecorder {
		return request(server, http.MethodDelete, janPath+"/budget/savings", "")
	}
	requireRefused(t, remove(), "month-finished", "2026-02")
	reopen(t, server, febPath)
	putNoContent(t, server, febPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":null}`)
	requireStatus(t, remove(), http.StatusNoContent)
	requireBalance(t, server, "2026-02", "fwn", 1000000)
}

func TestAnItemWithOnlyItsFirstBalanceIsDeletedAtOnceOnlyFromItsMonth(t *testing.T) {
	server := skarbonkaServer(t)
	res := retireItem(server, "fwn", "2026-02")
	requireStatus(t, res, http.StatusConflict)
	if want := `"value":{"kind":"balance","month":"2026-01"}`; !strings.Contains(res.Body.String(), want) {
		t.Fatalf("body = %s, want %s", res.Body, want)
	}
	requireBalance(t, server, "2026-02", "fwn", 1000000)
	requireStatus(t, retireItem(server, "fwn", "2026-01"), http.StatusNoContent)
}

func TestTodayIsTheDateInPoland(t *testing.T) {
	db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeDatabase(t, db) })
	// The container runs in UTC, where it is still the day before.
	now := time.Date(2026, time.March, 9, 23, 30, 0, 0, time.UTC)
	server := command.NewServer(nil, db, func() time.Time { return now })
	putNoContent(t, server, "/api/snapshot-items/fwn", `{"name":"FWN","kind":"fund","activeFrom":"2026-01"}`)
	putNoContent(t, server, marPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	putNoContent(t, server, marPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":1}`)
	if got := entryIn(t, server, "2026-03", "fwn").Transactions[0].Day; got != "2026-03-10" {
		t.Errorf("day = %s, want 10 March", got)
	}
	now = time.Date(2026, time.March, 31, 22, 30, 0, 0, time.UTC)
	if body := request(server, http.MethodGet, "/api/bills", "").Body.String(); !strings.Contains(body, `"month":"2026-04"`) {
		t.Errorf("bills = %s, want April's", body)
	}
}
