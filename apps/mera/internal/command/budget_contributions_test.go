package command_test

import (
	"net/http"
	"path/filepath"
	"slices"
	"testing"
)

func TestFWDAndFWNContributionsAreOrdinaryBudgetEntries(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	march, april := "/api/months/2026-03/budget/", "/api/months/2026-04/budget/"
	putNoContent(t, server, march+"fwd",
		`{"name":"Wpłata na FWD","kind":"fixed","defaultAmountGrosz":5000,"cadence":"weekly","payday":"saturday"}`)
	putNoContent(t, server, march+"fwn", `{"name":"Wpłata na FWN","kind":"variable","defaultAmountGrosz":null}`)
	expectAmount(t, readBudgetEntry(t, server, "2026-03", "fwd").Planned, 20000)
	putNoContent(t, server, march+"fwd/recorded-amount", `{"recordedAmountGrosz":20000}`)

	putNoContent(t, server, "/api/months/2026-04/budget-suggestions", `{"suggestions":[{"entryId":"fwd","amountGrosz":25000}]}`)
	expectAmount(t, readBudgetEntry(t, server, "2026-04", "fwd").Recorded, 25000)
	putNoContent(t, server, april+"fwd/rule", `{"kind":"variable","defaultAmountGrosz":null}`)
	if entry := readBudgetEntry(t, server, "2026-04", "fwd"); entry.Kind != "variable" {
		t.Fatalf("FWD entry = %+v, want a variable one", entry)
	}
}

func TestAnEntryIsAddedTogetherWithItsBalance(t *testing.T) {
	server, closeDB := snapshotServer(t, filepath.Join(t.TempDir(), "mera.db"))
	defer closeDB()
	putNoContent(t, server, "/api/snapshot-items/fwn", `{"name":"FWN","kind":"fund","activeFrom":"2026-01"}`)
	putNoContent(t, server, "/api/snapshot-items/debt", `{"name":"Kredyt","kind":"liability","activeFrom":"2026-01"}`)
	setAmount(t, server, "/api/months/2026-01", "fwn", 100000)

	refused := request(server, http.MethodPut, "/api/months/2026-02/budget/savings",
		`{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"debt"}`)
	requireStatus(t, refused, http.StatusConflict)
	// Nothing of the refused entry stays, so the same ID can be added with another balance.
	for range 2 {
		putNoContent(t, server, "/api/months/2026-02/budget/savings",
			`{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	}
	putNoContent(t, server, "/api/months/2026-02/budget/savings/recorded-amount", `{"recordedAmountGrosz":25000}`)
	requireBalance(t, server, "2026-02", "fwn", 125000)
}

// requireType checks an entry's type in a month, and the ID and name of where it goes.
func requireType(t *testing.T, server http.Handler, month, id, want string, destination ...string) {
	t.Helper()
	entry := readBudgetEntry(t, server, month, id)
	var got []string
	if entry.Destination != nil {
		got = []string{entry.Destination.ID, entry.Destination.Name}
	}
	if entry.Type != want || !slices.Equal(got, destination) {
		t.Fatalf("%s in %s is %q to %v, want %q to %v", id, month, entry.Type, got, want, destination)
	}
}

func TestAnEntryThatGoesToAnItemOfSaldaIsAContribution(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/car", `{"name":"Auto","kind":"asset","activeFrom":"2026-01"}`)
	putNoContent(t, server, janPath+"/budget/salary", `{"name":"Pensja","direction":"income","kind":"variable","defaultAmountGrosz":null}`)
	putNoContent(t, server, janPath+"/budget/rent", `{"name":"Czynsz","kind":"fixed","defaultAmountGrosz":100}`)
	putNoContent(t, server, janPath+"/budget/savings", `{"name":"Wpłata","kind":"fixed","defaultAmountGrosz":100,"destinationId":"fwn"}`)
	putNoContent(t, server, janPath+"/budget/repairs", `{"name":"Remont","kind":"variable","defaultAmountGrosz":null,"destinationId":"car"}`)
	requireType(t, server, "2026-01", "salary", "income")
	requireType(t, server, "2026-01", "rent", "expense")
	requireType(t, server, "2026-01", "savings", "contribution", "fwn", "FWN")
	requireType(t, server, "2026-01", "repairs", "contribution", "car", "Auto")

	// It is the same once an amount is recorded, and changes both ways from a month on.
	putNoContent(t, server, febPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":0}`)
	requireType(t, server, "2026-02", "savings", "contribution", "fwn", "FWN")
	putNoContent(t, server, febPath+"/budget/savings/destination", `{"destinationId":null}`)
	putNoContent(t, server, febPath+"/budget/rent/destination", `{"destinationId":"car"}`)
	requireType(t, server, "2026-01", "savings", "contribution", "fwn", "FWN")
	requireType(t, server, "2026-01", "rent", "expense")
	for _, month := range []string{"2026-02", "2026-03"} {
		requireType(t, server, month, "savings", "expense")
		requireType(t, server, month, "rent", "contribution", "car", "Auto")
	}
}

func TestARecordedAmountShowsWhereItWentWhateverTheEntrySaysLater(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/fwd", `{"name":"FWD","kind":"fund","activeFrom":"2026-01"}`)
	for id, destination := range map[string]string{"savings": `"fwn"`, "plain": "null"} {
		putNoContent(t, server, janPath+"/budget/"+id, `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":`+destination+`}`)
		putNoContent(t, server, marPath+"/budget/"+id+"/recorded-amount", `{"recordedAmountGrosz":500}`)
	}
	// From February on, both go elsewhere. March keeps what it has recorded.
	putNoContent(t, server, febPath+"/budget/savings/destination", `{"destinationId":"fwd"}`)
	putNoContent(t, server, febPath+"/budget/plain/destination", `{"destinationId":"fwd"}`)
	requireType(t, server, "2026-02", "savings", "contribution", "fwd", "FWD")
	requireType(t, server, "2026-03", "savings", "contribution", "fwn", "FWN")
	requireType(t, server, "2026-03", "plain", "expense")
	putNoContent(t, server, febPath+"/budget/savings/destination", `{"destinationId":null}`)
	requireType(t, server, "2026-03", "savings", "contribution", "fwn", "FWN")

	// Nothing recorded, the entry's own destination counts again.
	for _, id := range []string{"savings", "plain"} {
		putNoContent(t, server, marPath+"/budget/"+id+"/recorded-amount", `{"recordedAmountGrosz":null}`)
	}
	requireType(t, server, "2026-03", "savings", "expense")
	requireType(t, server, "2026-03", "plain", "contribution", "fwd", "FWD")
}

func TestAFinishedMonthNamesAnItemThatIsNoLongerActive(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/bike", `{"name":"Rower","kind":"fund","activeFrom":"2026-01"}`)
	putNoContent(t, server, janPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"bike"}`)
	putNoContent(t, server, janPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":500}`)
	finishWithoutBudget(t, server, janPath)
	requireType(t, server, "2026-01", "savings", "contribution", "bike", "Rower")

	putNoContent(t, server, febPath+"/budget/savings/destination", `{"destinationId":"fwn"}`)
	transact(t, server, "bike", "spent", "2026-02-02", -500)
	requireStatus(t, retireItem(server, "bike", "2026-03"), http.StatusNoContent)
	requireType(t, server, "2026-01", "savings", "contribution", "bike", "Rower")
	requireType(t, server, "2026-03", "savings", "contribution", "fwn", "FWN")
	// A name is a label of the item, in finished months too.
	putNoContent(t, server, "/api/snapshot-items/fwn/name", `{"name":"FWN 2026"}`)
	requireType(t, server, "2026-03", "savings", "contribution", "fwn", "FWN 2026")
}

func TestATypeChangeTakesTheMonthsRecordedAmountToSaldaAndBack(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, janPath+"/budget/trip", `{"name":"Urlop","kind":"variable","defaultAmountGrosz":null}`)
	for _, month := range []string{janPath, febPath} {
		putNoContent(t, server, month+"/budget/trip/recorded-amount", `{"recordedAmountGrosz":500}`)
	}
	requireTransactions := func(month string, want int) {
		t.Helper()
		if got := len(entryIn(t, server, month, "fwn").Transactions); got != want {
			t.Fatalf("%d transactions in %s, want %d", got, month, want)
		}
	}
	requireTransactions("2026-02", 0)

	putNoContent(t, server, febPath+"/budget/trip/destination", `{"destinationId":"fwn"}`)
	requireType(t, server, "2026-01", "trip", "expense")
	requireType(t, server, "2026-02", "trip", "contribution", "fwn", "FWN")
	requireType(t, server, "2026-03", "trip", "contribution", "fwn", "FWN")
	// January has only the opening transaction.
	requireTransactions("2026-01", 1)
	requireTransactions("2026-02", 1)
	requireBalance(t, server, "2026-02", "fwn", 1000500)

	putNoContent(t, server, febPath+"/budget/trip/destination", `{"destinationId":null}`)
	requireType(t, server, "2026-02", "trip", "expense")
	requireType(t, server, "2026-03", "trip", "expense")
	requireTransactions("2026-02", 0)
	requireBalance(t, server, "2026-02", "fwn", 1000000)
	expectAmount(t, readBudgetEntry(t, server, "2026-02", "trip").Recorded, 500)
}

func TestATypeChangeThatMovesABalanceOfAFinishedMonthIsRefused(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, janPath+"/budget/trip", `{"name":"Urlop","kind":"variable","defaultAmountGrosz":null}`)
	putNoContent(t, server, janPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null,"destinationId":"fwn"}`)
	for _, month := range []string{janPath, febPath} {
		for _, id := range []string{"trip", "savings"} {
			putNoContent(t, server, month+"/budget/"+id+"/recorded-amount", `{"recordedAmountGrosz":500}`)
		}
	}
	finishWithoutBudget(t, server, febPath)
	// January is open, but February's balances build on it.
	for _, month := range []string{janPath, febPath} {
		requireRefused(t, request(server, http.MethodPut, month+"/budget/trip/destination", `{"destinationId":"fwn"}`), "month-finished", "2026-02")
		requireRefused(t, request(server, http.MethodPut, month+"/budget/savings/destination", `{"destinationId":null}`), "month-finished", "2026-02")
	}
	for _, month := range []string{"2026-01", "2026-02", "2026-03"} {
		requireType(t, server, month, "trip", "expense")
		requireType(t, server, month, "savings", "contribution", "fwn", "FWN")
	}
	requireBalance(t, server, "2026-02", "fwn", 1001000)

	reopen(t, server, febPath)
	putNoContent(t, server, janPath+"/budget/trip/destination", `{"destinationId":"fwn"}`)
	requireType(t, server, "2026-01", "trip", "contribution", "fwn", "FWN")
}

// The original entry is the only one that a month can be finished without an amount for.
func TestATypeChangeThatReachesABlankEntryOfAFinishedMonthIsRefused(t *testing.T) {
	server := skarbonkaServer(t)
	const original = "/budget/monthly-amount"
	requireMonthStatus(t, request(server, http.MethodPut, febPath+"/status", `{"status":"finished"}`), "finished")
	requireType(t, server, "2026-02", "monthly-amount", "expense")

	// January is open and has nothing recorded, but February would follow it.
	res := request(server, http.MethodPut, janPath+original+"/destination", `{"destinationId":"fwn"}`)
	requireRefused(t, res, "month-finished", "2026-02")
	for _, month := range []string{"2026-01", "2026-02", "2026-03"} {
		requireType(t, server, month, "monthly-amount", "expense")
	}
}

func TestATypeChangeBeforeAFinishedMonthIsAllowedWhenThatMonthStaysAsItIs(t *testing.T) {
	const destination = "/budget/monthly-amount/destination"
	for name, prepare := range map[string]func(server http.Handler){
		"it has an amount of its own": func(server http.Handler) {
			putNoContent(t, server, febPath+"/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`)
		},
		"it has a destination of its own": func(server http.Handler) {
			putNoContent(t, server, febPath+destination, `{"destinationId":null}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := skarbonkaServer(t)
			prepare(server)
			requireMonthStatus(t, request(server, http.MethodPut, febPath+"/status", `{"status":"finished"}`), "finished")
			putNoContent(t, server, janPath+destination, `{"destinationId":"fwn"}`)
			requireType(t, server, "2026-01", "monthly-amount", "contribution", "fwn", "FWN")
			requireType(t, server, "2026-02", "monthly-amount", "expense")
		})
	}
}
