package command_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

type billCharge struct {
	Month  int   `json:"month"`
	Amount int64 `json:"amountGrosz"`
}

type billPayment struct {
	Month  string  `json:"month"`
	Date   *string `json:"date"`
	Amount int64   `json:"amountGrosz"`
}

type billWeekly struct {
	Weekday string `json:"weekday"`
	Amount  int64  `json:"amountGrosz"`
	Months  []int  `json:"months"`
}

type billResponse struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Charges    []billCharge `json:"charges"`
	Charge     *int64       `json:"chargeGrosz"`
	Next       billPayment  `json:"nextPayment"`
	Day        *int         `json:"paymentDay"`
	Weekly     *billWeekly  `json:"weekly"`
	Payments   *int         `json:"paymentsInMonth"`
	LinkedID   *string      `json:"linkedItemId"`
	LinkedName *string      `json:"linkedItemName"`
	LinkedGone bool         `json:"linkedItemRetired"`
	Method     string       `json:"paymentMethod"`
}

type billsResponse struct {
	Month     string         `json:"month"`
	Bills     []billResponse `json:"bills"`
	AmountDue int64          `json:"amountDueGrosz"`
	Manual    int64          `json:"manualAmountDueGrosz"`
	Average   int64          `json:"monthlyAverageGrosz"`
}

func readBills(t *testing.T, server http.Handler) billsResponse {
	t.Helper()
	return readBillsAt(t, server, "/api/bills")
}

func readBillsAt(t *testing.T, server http.Handler, path string) billsResponse {
	t.Helper()
	res := request(server, http.MethodGet, path, "")
	requireStatus(t, res, http.StatusOK)
	var plan billsResponse
	if err := json.Unmarshal(res.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	return plan
}

func addBill(t *testing.T, server http.Handler, body string) {
	t.Helper()
	requireStatus(t, request(server, http.MethodPost, "/api/bills", body), http.StatusNoContent)
}

func billNames(plan billsResponse) []string {
	names := []string{}
	for _, bill := range plan.Bills {
		names = append(names, bill.Name)
	}
	return names
}

func TestBillsShowWhatIsDueInTheMonthAskedForAndTheNextPayments(t *testing.T) {
	server := serverIn(t, 2027, time.September)
	addBill(t, server, `{"id":"insurance","name":"Ubezpieczenie","charges":[{"month":9,"amountGrosz":120000}],"paymentMethod":"manual"}`)
	addBill(t, server, `{"id":"water","name":"Woda","charges":[
		{"month":10,"amountGrosz":25001},{"month":1,"amountGrosz":25002},{"month":4,"amountGrosz":25003},{"month":7,"amountGrosz":25004}]}`)
	for path, want := range map[string]struct {
		month       string
		due, manual int64
		charged     string
		insurance   billPayment
		water       billPayment
	}{
		// Without a month, the current one.
		"/api/bills":               {"2027-09", 120000, 120000, "insurance", billPayment{"2028-09", nil, 120000}, billPayment{"2027-10", nil, 25001}},
		"/api/bills?month=2027-10": {"2027-10", 25001, 0, "water", billPayment{"2028-09", nil, 120000}, billPayment{"2028-01", nil, 25002}},
		"/api/bills?month=2026-12": {"2026-12", 0, 0, "", billPayment{"2027-09", nil, 120000}, billPayment{"2027-01", nil, 25002}},
	} {
		plan := readBillsAt(t, server, path)
		// 2 200,10 zł a year is 183,34 zł a month.
		if plan.Month != want.month || plan.AmountDue != want.due || plan.Manual != want.manual || plan.Average != 18300 {
			t.Errorf("%s = %+v", path, plan)
		}
		if plan.Bills[0].Next != want.insurance || plan.Bills[1].Next != want.water {
			t.Errorf("%s: next payments %+v, %+v", path, plan.Bills[0].Next, plan.Bills[1].Next)
		}
		for _, bill := range plan.Bills {
			if (bill.Charge != nil) != (bill.ID == want.charged) {
				t.Errorf("%s: %s charges %v", path, bill.ID, bill.Charge)
			}
		}
	}
	if water := readBills(t, server).Bills[1]; len(water.Charges) != 4 || water.Charges[0] != (billCharge{1, 25002}) {
		t.Errorf("water = %+v, want its charges in calendar order", water)
	}
	for _, month := range []string{"2027-13", "0000-01", "2027"} {
		requireStatus(t, request(server, http.MethodGet, "/api/bills?month="+month, ""), http.StatusUnprocessableEntity)
	}
}

func TestBillsNeedANameAndCharges(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	for name, body := range map[string]string{
		"no name":          `{"id":"x","name":"  ","charges":[{"month":1,"amountGrosz":100}]}`,
		"no charges":       `{"id":"x","name":"X"}`,
		"empty charges":    `{"id":"x","name":"X","charges":[]}`,
		"an annual cost":   `{"id":"x","name":"X","annualCostGrosz":100}`,
		"duplicate months": `{"id":"x","name":"X","charges":[{"month":3,"amountGrosz":100},{"month":3,"amountGrosz":200}]}`,
		"month 13":         `{"id":"x","name":"X","charges":[{"month":13,"amountGrosz":100}]}`,
		"negative charge":  `{"id":"x","name":"X","charges":[{"month":1,"amountGrosz":-1}]}`,
	} {
		if res := request(server, http.MethodPost, "/api/bills", body); res.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422: %s", name, res.Code, res.Body)
		}
	}
	if plan := readBills(t, server); len(plan.Bills) != 0 {
		t.Fatalf("bills = %+v, want none", plan.Bills)
	}
	// A charge of nothing is still a known month.
	addBill(t, server, `{"id":"free","name":"Darmowe","charges":[{"month":3,"amountGrosz":0}]}`)
	if free := readBills(t, server).Bills[0]; free.Charge == nil || *free.Charge != 0 {
		t.Fatalf("free = %+v", free)
	}
}

func TestBillsAreDeletedForGoodAndNewOnesGoLast(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	for _, id := range []string{"a", "b", "c"} {
		addBill(t, server, `{"id":"`+id+`","name":"`+strings.ToUpper(id)+`","charges":[{"month":3,"amountGrosz":1200}]}`)
	}
	requireStatus(t, request(server, http.MethodDelete, "/api/bills/b", ""), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodDelete, "/api/bills/b", ""), http.StatusConflict)
	// A deleted opłata's name is free again, and a new one goes last.
	addBill(t, server, `{"id":"b2","name":"b","charges":[{"month":3,"amountGrosz":1200}]}`)
	if got := billNames(readBills(t, server)); !slices.Equal(got, []string{"A", "C", "b"}) {
		t.Fatalf("bills = %v, want A C b", got)
	}
}

func TestBillNamesAreUniqueIgnoringCase(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	addBill(t, server, `{"id":"power","name":"Prąd","charges":[{"month":3,"amountGrosz":120000}]}`)
	requireStatus(t, request(server, http.MethodPost, "/api/bills", `{"id":"power-2","name":" PRĄD ","charges":[{"month":3,"amountGrosz":1}]}`), http.StatusConflict)
	requireStatus(t, request(server, http.MethodPost, "/api/bills", `{"id":"power","name":"Gaz","charges":[{"month":3,"amountGrosz":1}]}`), http.StatusConflict)
	if got := billNames(readBills(t, server)); !slices.Equal(got, []string{"Prąd"}) {
		t.Fatalf("bills = %v", got)
	}
}

func TestBillRetriedWithTheSameSaveIDIsAddedOnce(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	add := func() int {
		req := httptest.NewRequest(http.MethodPost, "http://localhost/api/bills",
			strings.NewReader(`{"id":"power","name":"Prąd","charges":[{"month":3,"amountGrosz":120000}]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "2c4f9a8e-0d1b-4e6f-9a3c-5b7d8e9f0a1b")
		res := httptest.NewRecorder()
		server.ServeHTTP(res, req)
		return res.Code
	}
	if first, retry := add(), add(); first != http.StatusNoContent || retry != http.StatusNoContent {
		t.Fatalf("add returned %d, then %d on retry", first, retry)
	}
	if got := billNames(readBills(t, server)); !slices.Equal(got, []string{"Prąd"}) {
		t.Fatalf("bills = %v", got)
	}
}

func TestBillsStayEditableWhileAMonthIsFinished(t *testing.T) {
	server := serverIn(t, 2026, time.January)
	putNoContent(t, server, "/api/snapshot-items/checking", `{"name":"Checking","kind":"account","activeFrom":"2026-01"}`)
	setAmount(t, server, "/api/months/2026-01", "checking", 100000)
	requireStatus(t, request(server, http.MethodPut, "/api/months/2026-01/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/months/2026-01/status", `{"status":"finished"}`), http.StatusOK)

	addBill(t, server, `{"id":"power","name":"Prąd","charges":[{"month":1,"amountGrosz":12000}]}`)
	if plan := readBills(t, server); plan.AmountDue != 12000 {
		t.Fatalf("plan = %+v", plan)
	}
	requireStatus(t, request(server, http.MethodDelete, "/api/bills/power", ""), http.StatusNoContent)
}

func putBill(server http.Handler, id, body string) *httptest.ResponseRecorder {
	return request(server, http.MethodPut, "/api/bills/"+id, body)
}

func TestABillIsRenamedWithoutClashingWithAnotherName(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	addBill(t, server, `{"id":"power","name":"Prąd","charges":[{"month":3,"amountGrosz":120000}]}`)
	addBill(t, server, `{"id":"gas","name":"Gaz","charges":[{"month":3,"amountGrosz":60000}]}`)
	requireStatus(t, putBill(server, "power", `{"name":"Elektryczność","charges":[{"month":3,"amountGrosz":120000}]}`), http.StatusNoContent)
	// Keeping its own name, even in another case, is not a clash.
	requireStatus(t, putBill(server, "gas", `{"name":"GAZ","charges":[{"month":3,"amountGrosz":60000}]}`), http.StatusNoContent)
	requireStatus(t, putBill(server, "gas", `{"name":" elektryczność ","charges":[{"month":3,"amountGrosz":60000}]}`), http.StatusConflict)
	if got := billNames(readBills(t, server)); !slices.Equal(got, []string{"Elektryczność", "GAZ"}) {
		t.Fatalf("bills = %v", got)
	}
}

func TestEditingABillValidatesLikeAdding(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	addBill(t, server, `{"id":"power","name":"Prąd","charges":[{"month":3,"amountGrosz":120000}]}`)
	for name, body := range map[string]string{
		"no name":          `{"name":" ","charges":[{"month":3,"amountGrosz":100}]}`,
		"nothing":          `{"name":"X"}`,
		"an annual cost":   `{"name":"X","annualCostGrosz":100}`,
		"duplicate months": `{"name":"X","charges":[{"month":3,"amountGrosz":100},{"month":3,"amountGrosz":200}]}`,
		"negative charge":  `{"name":"X","charges":[{"month":1,"amountGrosz":-1}]}`,
	} {
		if res := putBill(server, "power", body); res.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422: %s", name, res.Code, res.Body)
		}
	}
	if power := readBills(t, server).Bills[0]; power.Name != "Prąd" || !slices.Equal(power.Charges, []billCharge{{3, 120000}}) {
		t.Fatalf("power = %+v", power)
	}
}

func TestEditingAnUnknownBillIsRefused(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	requireStatus(t, putBill(server, "nope", `{"name":"X","charges":[{"month":3,"amountGrosz":100}]}`), http.StatusConflict)
}

func TestABillIsEditableWhileAMonthIsFinished(t *testing.T) {
	server := serverIn(t, 2026, time.January)
	putNoContent(t, server, "/api/snapshot-items/checking", `{"name":"Checking","kind":"account","activeFrom":"2026-01"}`)
	setAmount(t, server, "/api/months/2026-01", "checking", 100000)
	requireStatus(t, request(server, http.MethodPut, "/api/months/2026-01/budget/monthly-amount/recorded-amount", `{"recordedAmountGrosz":0}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/months/2026-01/status", `{"status":"finished"}`), http.StatusOK)
	addBill(t, server, `{"id":"power","name":"Prąd","charges":[{"month":1,"amountGrosz":12000}]}`)
	requireStatus(t, putBill(server, "power", `{"name":"Prąd","charges":[{"month":1,"amountGrosz":18000}]}`), http.StatusNoContent)
	if plan := readBills(t, server); plan.AmountDue != 18000 {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestBillEditRetriedWithTheSameSaveIDIsApplied(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	addBill(t, server, `{"id":"power","name":"Prąd","charges":[{"month":3,"amountGrosz":120000}]}`)
	edit := func() int {
		req := httptest.NewRequest(http.MethodPut, "http://localhost/api/bills/power",
			strings.NewReader(`{"name":"Gaz","charges":[{"month":3,"amountGrosz":1200}]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "3c4f9a8e-0d1b-4e6f-9a3c-5b7d8e9f0a1b")
		res := httptest.NewRecorder()
		server.ServeHTTP(res, req)
		return res.Code
	}
	if first, retry := edit(), edit(); first != http.StatusNoContent || retry != http.StatusNoContent {
		t.Fatalf("edit returned %d, then %d on retry", first, retry)
	}
}

func TestBillsOrderFullAndPartialSurvivingAddAndDeleteAndRefuseUnknownIDs(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	for _, id := range []string{"a", "b", "c", "d"} {
		addBill(t, server, `{"id":"`+id+`","name":"`+strings.ToUpper(id)+`","charges":[{"month":3,"amountGrosz":1200}]}`)
	}
	putNoContent(t, server, "/api/bill-order", `{"itemIds":["d","c","b","a"]}`)
	if got := billNames(readBills(t, server)); !slices.Equal(got, []string{"D", "C", "B", "A"}) {
		t.Fatalf("full order = %v", got)
	}
	// A partial list swaps only the places its opłaty hold.
	putNoContent(t, server, "/api/bill-order", `{"itemIds":["a","d"]}`)
	if got := billNames(readBills(t, server)); !slices.Equal(got, []string{"A", "C", "B", "D"}) {
		t.Fatalf("partial order = %v", got)
	}
	requireStatus(t, request(server, http.MethodPut, "/api/bill-order", `{"itemIds":["a","a"]}`), http.StatusUnprocessableEntity)
	requireStatus(t, request(server, http.MethodPut, "/api/bill-order", `{"itemIds":["a","x"]}`), http.StatusConflict)

	requireStatus(t, request(server, http.MethodDelete, "/api/bills/c", ""), http.StatusNoContent)
	addBill(t, server, `{"id":"e","name":"E","charges":[{"month":3,"amountGrosz":1200}]}`)
	if got := billNames(readBills(t, server)); !slices.Equal(got, []string{"A", "B", "D", "E"}) {
		t.Fatalf("after delete and add = %v", got)
	}
}

func saldaItem(t *testing.T, server http.Handler, id, body string) {
	t.Helper()
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/"+id, body), http.StatusNoContent)
}

func TestBillsLinkToASaldaAccountOrSkarbonkaForInformationOnly(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	saldaItem(t, server, "lipabank", `{"name":"LipaBank","kind":"account","activeFrom":"2027-01"}`)
	saldaItem(t, server, "power-fund", `{"name":"Prąd","kind":"fund","activeFrom":"2027-01","accountId":"lipabank"}`)
	saldaItem(t, server, "savings", `{"name":"Lokata","kind":"deposit","activeFrom":"2027-01"}`)
	setAmount(t, server, "/api/months/2027-03", "lipabank", 50000)
	before := request(server, http.MethodGet, "/api/months/2027-03/snapshot", "").Body.String()

	addBill(t, server, `{"id":"a","name":"Internet","charges":[{"month":3,"amountGrosz":1200}],"linkedItemId":"lipabank"}`)
	addBill(t, server, `{"id":"b","name":"Prąd","charges":[{"month":3,"amountGrosz":1200}],"linkedItemId":"power-fund"}`)
	addBill(t, server, `{"id":"c","name":"Woda","charges":[{"month":3,"amountGrosz":1200}]}`)
	plan := readBills(t, server)
	if l := plan.Bills[0]; l.LinkedID == nil || *l.LinkedID != "lipabank" || l.LinkedName == nil || *l.LinkedName != "LipaBank" || l.LinkedGone {
		t.Fatalf("account link = %+v", l)
	}
	if l := plan.Bills[1]; l.LinkedName == nil || *l.LinkedName != "Prąd" {
		t.Fatalf("skarbonka link = %+v", l)
	}
	if l := plan.Bills[2]; l.LinkedID != nil || l.LinkedName != nil || l.LinkedGone {
		t.Fatalf("unlinked = %+v", l)
	}

	for _, id := range []string{"savings", "nope"} {
		requireStatus(t, request(server, http.MethodPost, "/api/bills", `{"id":"x","name":"X","charges":[{"month":3,"amountGrosz":1}],"linkedItemId":"`+id+`"}`), http.StatusUnprocessableEntity)
		requireStatus(t, request(server, http.MethodPut, "/api/bills/c", `{"name":"Woda","charges":[{"month":3,"amountGrosz":1200}],"linkedItemId":"`+id+`"}`), http.StatusUnprocessableEntity)
	}

	// Clearing the link is a change without linkedItemId.
	requireStatus(t, request(server, http.MethodPut, "/api/bills/a", `{"name":"Internet","charges":[{"month":3,"amountGrosz":1200}]}`), http.StatusNoContent)
	if l := readBills(t, server).Bills[0]; l.LinkedID != nil || l.LinkedName != nil {
		t.Fatalf("cleared link = %+v", l)
	}
	if after := request(server, http.MethodGet, "/api/months/2027-03/snapshot", "").Body.String(); after != before {
		t.Fatalf("snapshot changed by links:\n%s\n%s", before, after)
	}
}

func TestRetiringALinkedItemIsAllowedAndTheBillReportsItRetired(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	saldaItem(t, server, "old", `{"name":"Stare konto","kind":"account","activeFrom":"2027-01"}`)
	addBill(t, server, `{"id":"a","name":"Internet","charges":[{"month":3,"amountGrosz":1200}],"linkedItemId":"old"}`)
	if l := readBills(t, server).Bills[0]; l.LinkedGone {
		t.Fatalf("active item reported retired: %+v", l)
	}
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/old/retirement", `{"retiredFrom":"2027-02"}`), http.StatusNoContent)
	l := readBills(t, server).Bills[0]
	if l.LinkedID == nil || *l.LinkedID != "old" || l.LinkedName == nil || *l.LinkedName != "Stare konto" || !l.LinkedGone {
		t.Fatalf("after retirement = %+v", l)
	}
	// Saving the opłata keeps a retired link.
	requireStatus(t, request(server, http.MethodPut, "/api/bills/a", `{"name":"Internet 2","charges":[{"month":3,"amountGrosz":1200}],"linkedItemId":"old"}`), http.StatusNoContent)
}

func TestABillIsPaidAutomaticallyUnlessSaidOtherwiseAndTheMethodRoundTrips(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	addBill(t, server, `{"id":"power","name":"Prąd","charges":[{"month":3,"amountGrosz":120000}]}`)
	addBill(t, server, `{"id":"rent","name":"Czynsz","charges":[{"month":3,"amountGrosz":120000}],"paymentMethod":"manual"}`)
	if got := readBills(t, server).Bills; got[0].Method != "automatic" || got[1].Method != "manual" {
		t.Fatalf("methods = %q, %q", got[0].Method, got[1].Method)
	}
	requireStatus(t, putBill(server, "power", `{"name":"Prąd","charges":[{"month":3,"amountGrosz":120000}],"paymentMethod":"manual"}`), http.StatusNoContent)
	requireStatus(t, putBill(server, "rent", `{"name":"Czynsz","charges":[{"month":3,"amountGrosz":120000}]}`), http.StatusNoContent)
	if got := readBills(t, server).Bills; got[0].Method != "manual" || got[1].Method != "automatic" {
		t.Fatalf("after edit: %q, %q", got[0].Method, got[1].Method)
	}
}

func TestAnInvalidPaymentMethodIsRejected(t *testing.T) {
	server := serverIn(t, 2027, time.March)
	res := request(server, http.MethodPost, "/api/bills", `{"id":"power","name":"Prąd","charges":[{"month":3,"amountGrosz":100}],"paymentMethod":"cash"}`)
	requireStatus(t, res, http.StatusUnprocessableEntity)
	addBill(t, server, `{"id":"power","name":"Prąd","charges":[{"month":3,"amountGrosz":100}]}`)
	requireStatus(t, putBill(server, "power", `{"name":"Prąd","charges":[{"month":3,"amountGrosz":100}],"paymentMethod":"cash"}`), http.StatusUnprocessableEntity)
}
