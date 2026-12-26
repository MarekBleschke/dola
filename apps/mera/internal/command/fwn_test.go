package command_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

type fwnExpenseResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AmountGrosz int64  `json:"amountGrosz"`
}

type fwnResponse struct {
	Year                    int                  `json:"year"`
	RecurringExpenses       []fwnExpenseResponse `json:"recurringExpenses"`
	OneOffExpenses          []fwnExpenseResponse `json:"oneOffExpenses"`
	AnnualCostsGrosz        int64                `json:"annualCostsGrosz"`
	SuggestedMonthlyGrosz   int64                `json:"suggestedMonthlyGrosz"`
	RecurringInPreviousYear bool                 `json:"recurringInPreviousYear"`
}

func readFWNPlan(t *testing.T, server http.Handler, year string) fwnResponse {
	t.Helper()
	res := request(server, http.MethodGet, "/api/fwn/"+year, "")
	requireStatus(t, res, http.StatusOK)
	var plan fwnResponse
	if err := json.Unmarshal(res.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	return plan
}

func addFWNExpense(t *testing.T, server http.Handler, year, id, kind, name string, amount int) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"kind": kind, "name": name, "amountGrosz": amount})
	putNoContent(t, server, "/api/fwn/"+year+"/expenses/"+id, string(body))
}

func expenseNames(expenses []fwnExpenseResponse) []string {
	names := make([]string, len(expenses))
	for i, expense := range expenses {
		names[i] = expense.Name
	}
	return names
}

func TestFWNSuggestsAnnualCostsSpreadOverTwelveMonths(t *testing.T) {
	server := serverIn(t, 2026, time.May)
	addFWNExpense(t, server, "2026", "insurance", "recurring", "Ubezpieczenie", 120000)
	addFWNExpense(t, server, "2026", "repair", "one-off", "Naprawa", 120005)

	plan := readFWNPlan(t, server, "2026")
	if plan.Year != 2026 || plan.AnnualCostsGrosz != 240005 || plan.SuggestedMonthlyGrosz != 20000 {
		t.Fatalf("plan = %+v, want 2 400,05 zł of annual costs suggesting 200 zł a month", plan)
	}
	if len(plan.RecurringExpenses) != 1 || plan.RecurringExpenses[0] != (fwnExpenseResponse{"insurance", "Ubezpieczenie", 120000}) ||
		len(plan.OneOffExpenses) != 1 || plan.OneOffExpenses[0] != (fwnExpenseResponse{"repair", "Naprawa", 120005}) {
		t.Fatalf("expenses = %+v / %+v", plan.RecurringExpenses, plan.OneOffExpenses)
	}
	if empty := readFWNPlan(t, server, "2027"); empty.SuggestedMonthlyGrosz != 0 || len(empty.RecurringExpenses) != 0 {
		t.Fatalf("another year = %+v, want no expenses", empty)
	}
}

func TestFWNRefusesASecondExpenseWithTheSameNameAndKindInAYear(t *testing.T) {
	server := serverIn(t, 2026, time.May)
	addFWNExpense(t, server, "2026", "insurance", "recurring", "Ubezpieczenie", 120000)
	addFWNExpense(t, server, "2026", "tyres", "recurring", "Opony", 80000)

	requireStatus(t, request(server, http.MethodPut, "/api/fwn/2026/expenses/insurance-2",
		`{"kind":"recurring","name":"  UBEZPIECZENIE ","amountGrosz":1}`), http.StatusConflict)
	requireStatus(t, request(server, http.MethodPut, "/api/fwn/2026/expenses/tyres/name", `{"name":"ubezpieczenie"}`), http.StatusConflict)

	// Another kind, another year, or the expense's own name in another case is fine.
	addFWNExpense(t, server, "2026", "insurance-claim", "one-off", "Ubezpieczenie", 5000)
	addFWNExpense(t, server, "2027", "insurance", "recurring", "Ubezpieczenie", 130000)
	putNoContent(t, server, "/api/fwn/2026/expenses/insurance/name", `{"name":" Ubezpieczenie OC "}`)
	putNoContent(t, server, "/api/fwn/2026/expenses/tyres/name", `{"name":"OPONY"}`)

	plan := readFWNPlan(t, server, "2026")
	if got := expenseNames(plan.RecurringExpenses); len(got) != 2 || got[0] != "Ubezpieczenie OC" || got[1] != "OPONY" {
		t.Fatalf("2026 recurring names = %q", got)
	}
	if got := expenseNames(readFWNPlan(t, server, "2027").RecurringExpenses); len(got) != 1 || got[0] != "Ubezpieczenie" {
		t.Fatalf("a rename reached 2027: %q", got)
	}
	requireStatus(t, request(server, http.MethodPut, "/api/fwn/2026/expenses/missing/name", `{"name":"Nowa"}`), http.StatusConflict)
}

func TestFWNSetsAnAmountAndDeletesAnExpenseInOneYearOnly(t *testing.T) {
	server := serverIn(t, 2026, time.May)
	addFWNExpense(t, server, "2026", "insurance", "recurring", "Ubezpieczenie", 120000)
	addFWNExpense(t, server, "2026", "repair", "one-off", "Naprawa", 60000)
	addFWNExpense(t, server, "2027", "insurance", "recurring", "Ubezpieczenie", 120000)

	putNoContent(t, server, "/api/fwn/2026/expenses/insurance/amount", `{"amountGrosz":240000}`)
	if plan := readFWNPlan(t, server, "2026"); plan.RecurringExpenses[0].AmountGrosz != 240000 || plan.SuggestedMonthlyGrosz != 25000 {
		t.Fatalf("after the new amount, plan = %+v", plan)
	}
	requireStatus(t, request(server, http.MethodPut, "/api/fwn/2026/expenses/insurance/amount", `{"amountGrosz":-1}`), http.StatusUnprocessableEntity)
	requireStatus(t, request(server, http.MethodPut, "/api/fwn/2026/expenses/missing/amount", `{"amountGrosz":1}`), http.StatusConflict)

	requireStatus(t, request(server, http.MethodDelete, "/api/fwn/2026/expenses/insurance", ""), http.StatusNoContent)
	if plan := readFWNPlan(t, server, "2026"); len(plan.RecurringExpenses) != 0 || plan.SuggestedMonthlyGrosz != 5000 {
		t.Fatalf("after deleting, 2026 = %+v", plan)
	}
	if plan := readFWNPlan(t, server, "2027"); len(plan.RecurringExpenses) != 1 || plan.RecurringExpenses[0].AmountGrosz != 120000 {
		t.Fatalf("2027 = %+v, want its own expense untouched", plan)
	}
	requireStatus(t, request(server, http.MethodDelete, "/api/fwn/2026/expenses/insurance", ""), http.StatusConflict)
}

func TestFWNOrdersExpensesWithinTheirPlacesPerYear(t *testing.T) {
	server := serverIn(t, 2026, time.May)
	for _, year := range []string{"2026", "2027"} {
		addFWNExpense(t, server, year, "a", "recurring", "A", 100)
		addFWNExpense(t, server, year, "x", "one-off", "X", 100)
		addFWNExpense(t, server, year, "b", "recurring", "B", 100)
		addFWNExpense(t, server, year, "c", "recurring", "C", 100)
	}

	putNoContent(t, server, "/api/fwn/2026/expense-order", `{"expenseIds":["c","a"]}`)
	plan := readFWNPlan(t, server, "2026")
	if got := expenseNames(plan.RecurringExpenses); len(got) != 3 || got[0] != "C" || got[1] != "B" || got[2] != "A" {
		t.Fatalf("2026 recurring order = %q, want C, B, A", got)
	}
	addFWNExpense(t, server, "2026", "d", "recurring", "D", 100)
	if got := expenseNames(readFWNPlan(t, server, "2026").RecurringExpenses); got[len(got)-1] != "D" {
		t.Fatalf("a new expense is not last: %q", got)
	}
	if got := expenseNames(readFWNPlan(t, server, "2027").RecurringExpenses); got[0] != "A" || got[1] != "B" || got[2] != "C" {
		t.Fatalf("2027 order changed: %q", got)
	}

	requireStatus(t, request(server, http.MethodPut, "/api/fwn/2026/expense-order", `{"expenseIds":["a","a"]}`), http.StatusUnprocessableEntity)
	requireStatus(t, request(server, http.MethodPut, "/api/fwn/2026/expense-order", `{"expenseIds":["a","missing"]}`), http.StatusConflict)
}

func TestFWNCopiesRecurringExpensesInOrderOnlyIntoAYearWithoutThem(t *testing.T) {
	server := serverIn(t, 2026, time.May)
	addFWNExpense(t, server, "2026", "insurance", "recurring", "Ubezpieczenie", 24000)
	addFWNExpense(t, server, "2026", "repair", "one-off", "Naprawa", 90000)
	addFWNExpense(t, server, "2026", "tyres", "recurring", "Opony", 12000)
	putNoContent(t, server, "/api/fwn/2026/expense-order", `{"expenseIds":["tyres","insurance"]}`)
	addFWNExpense(t, server, "2027", "trip", "one-off", "Wyjazd", 36000)
	if plan := readFWNPlan(t, server, "2027"); !plan.RecurringInPreviousYear {
		t.Fatal("2027 does not see 2026's recurring expenses")
	}

	requireStatus(t, request(server, http.MethodPost, "/api/fwn/2027/copy-recurring/2026", ""), http.StatusNoContent)
	copied := readFWNPlan(t, server, "2027")
	if got := expenseNames(copied.RecurringExpenses); len(got) != 2 || got[0] != "Opony" || got[1] != "Ubezpieczenie" {
		t.Fatalf("copied order = %q, want Opony, Ubezpieczenie", got)
	}
	if len(copied.OneOffExpenses) != 1 || copied.SuggestedMonthlyGrosz != 6000 {
		t.Fatalf("2027 = %+v, want its own one-off kept and 720 zł a year suggesting 60 zł a month", copied)
	}

	// The copies are expenses of their own.
	putNoContent(t, server, "/api/fwn/2027/expenses/insurance/amount", `{"amountGrosz":30000}`)
	putNoContent(t, server, "/api/fwn/2027/expenses/insurance/name", `{"name":"Ubezpieczenie OC"}`)
	putNoContent(t, server, "/api/fwn/2027/expense-order", `{"expenseIds":["insurance","tyres"]}`)
	source := readFWNPlan(t, server, "2026")
	if source.RecurringExpenses[0] != (fwnExpenseResponse{"tyres", "Opony", 12000}) ||
		source.RecurringExpenses[1] != (fwnExpenseResponse{"insurance", "Ubezpieczenie", 24000}) {
		t.Fatalf("editing the copies changed 2026: %+v", source.RecurringExpenses)
	}

	requireStatus(t, request(server, http.MethodPost, "/api/fwn/2027/copy-recurring/2026", ""), http.StatusConflict)
	addFWNExpense(t, server, "2028", "own", "recurring", "Własny", 100)
	requireStatus(t, request(server, http.MethodPost, "/api/fwn/2028/copy-recurring/2026", ""), http.StatusConflict)
	if got := expenseNames(readFWNPlan(t, server, "2028").RecurringExpenses); len(got) != 1 {
		t.Fatalf("copied into a year with recurring expenses: %q", got)
	}
	requireStatus(t, request(server, http.MethodPost, "/api/fwn/2026/copy-recurring/2026", ""), http.StatusUnprocessableEntity)
}
