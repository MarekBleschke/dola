package command_test

import (
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestAWeeklyBillChargesItsAmountOnEveryWeekdayOfItsMonths(t *testing.T) {
	server := serverIn(t, 2027, time.January)
	addBill(t, server, `{"id":"lessons","name":"Lekcje","paymentMethod":"manual",
		"weekly":{"weekday":"saturday","amountGrosz":5000,"months":[12,1,2,3,4,5,6,9,10,11]}}`)
	addBill(t, server, `{"id":"rent","name":"Czynsz","charges":[{"month":1,"amountGrosz":100},{"month":7,"amountGrosz":100}]}`)

	for month, want := range map[string]struct {
		due, manual int64
		charge      *int64
		payments    *int
		next        billPayment
	}{
		// Five Saturdays, then four, and none while it pauses.
		"2027-01": {25100, 25000, new(int64(25000)), new(5), billPayment{"2027-02", new("2027-02-06"), 5000}},
		"2027-02": {20000, 20000, new(int64(20000)), new(4), billPayment{"2027-03", new("2027-03-06"), 5000}},
		"2027-07": {100, 0, nil, nil, billPayment{"2027-09", new("2027-09-04"), 5000}},
	} {
		plan := readBillsAt(t, server, "/api/bills?month="+month)
		// 43 Saturdays of 50 zł and 2 zł for rent, over twelve months.
		if plan.AmountDue != want.due || plan.Manual != want.manual || plan.Average != 17900 {
			t.Errorf("%s = %+v", month, plan)
		}
		lessons := plan.Bills[0]
		if !reflect.DeepEqual(lessons.Charge, want.charge) || !reflect.DeepEqual(lessons.Payments, want.payments) || !reflect.DeepEqual(lessons.Next, want.next) {
			t.Errorf("%s: lessons = %+v", month, lessons)
		}
		requireBillsAmount(t, server, month, want.due)
	}
	lessons := readBills(t, server).Bills[0]
	if want := (&billWeekly{"saturday", 5000, []int{1, 2, 3, 4, 5, 6, 9, 10, 11, 12}}); !reflect.DeepEqual(lessons.Weekly, want) || len(lessons.Charges) != 0 {
		t.Errorf("lessons = %+v, want the weekly schedule with its months in order", lessons)
	}
}

func TestABillChangesBetweenMonthlyAndWeekly(t *testing.T) {
	server := serverIn(t, 2027, time.February)
	addBill(t, server, `{"id":"lessons","name":"Lekcje","charges":[{"month":2,"amountGrosz":100}],"paymentDay":10}`)
	requireStatus(t, putBill(server, "lessons", `{"name":"Lekcje","weekly":{"weekday":"monday","amountGrosz":300,"months":[2]}}`), http.StatusNoContent)
	if got := readBills(t, server).Bills[0]; *got.Charge != 1200 || got.Weekly == nil || got.Day != nil || len(got.Charges) != 0 {
		t.Fatalf("weekly = %+v", got)
	}
	requireStatus(t, putBill(server, "lessons", `{"name":"Lekcje","charges":[{"month":2,"amountGrosz":100}]}`), http.StatusNoContent)
	if got := readBills(t, server).Bills[0]; *got.Charge != 100 || got.Weekly != nil || !slices.Equal(got.Charges, []billCharge{{2, 100}}) {
		t.Fatalf("monthly = %+v", got)
	}
}

func TestAMonthlyBillKeepsItsPaymentDay(t *testing.T) {
	server := serverIn(t, 2027, time.January)
	addBill(t, server, `{"id":"net","name":"Internet","charges":[{"month":1,"amountGrosz":100},{"month":2,"amountGrosz":200}],"paymentDay":31}`)
	net := readBills(t, server).Bills[0]
	if net.Day == nil || *net.Day != 31 {
		t.Fatalf("net = %+v, want day 31", net)
	}
	// February's last day.
	if want := (billPayment{"2027-02", new("2027-02-28"), 200}); !reflect.DeepEqual(net.Next, want) {
		t.Fatalf("next = %+v, want %+v", net.Next, want)
	}
	requireStatus(t, putBill(server, "net", `{"name":"Internet","charges":[{"month":1,"amountGrosz":100}]}`), http.StatusNoContent)
	if net = readBills(t, server).Bills[0]; net.Day != nil || net.Next.Date != nil {
		t.Fatalf("net = %+v, want no day", net)
	}
}

func TestABillIsNeverBothMonthlyAndWeekly(t *testing.T) {
	server := serverIn(t, 2027, time.January)
	addBill(t, server, `{"id":"net","name":"Internet","charges":[{"month":1,"amountGrosz":100}]}`)
	const weekly = `"weekly":{"weekday":"monday","amountGrosz":100,"months":[1]}`
	for name, schedule := range map[string]string{
		"charges and weekly":       `"charges":[{"month":1,"amountGrosz":100}],` + weekly,
		"weekly and a payment day": `"paymentDay":5,` + weekly,
		"neither":                  `"paymentDay":5`,
		"day 0":                    `"paymentDay":0,"charges":[{"month":1,"amountGrosz":100}]`,
		"day 32":                   `"paymentDay":32,"charges":[{"month":1,"amountGrosz":100}]`,
		"no weekday":               `"weekly":{"amountGrosz":100,"months":[1]}`,
		"an unknown weekday":       `"weekly":{"weekday":"someday","amountGrosz":100,"months":[1]}`,
		"no weekly amount":         `"weekly":{"weekday":"monday","months":[1]}`,
		"a negative amount":        `"weekly":{"weekday":"monday","amountGrosz":-1,"months":[1]}`,
		"no months":                `"weekly":{"weekday":"monday","amountGrosz":100,"months":[]}`,
		"month 13":                 `"weekly":{"weekday":"monday","amountGrosz":100,"months":[13]}`,
		"a month twice":            `"weekly":{"weekday":"monday","amountGrosz":100,"months":[1,1]}`,
	} {
		if res := request(server, http.MethodPost, "/api/bills", `{"id":"x","name":"X",`+schedule+`}`); res.Code != http.StatusUnprocessableEntity {
			t.Errorf("add %s: status %d, want 422: %s", name, res.Code, res.Body)
		}
		if res := putBill(server, "net", `{"name":"Internet",`+schedule+`}`); res.Code != http.StatusUnprocessableEntity {
			t.Errorf("change %s: status %d, want 422: %s", name, res.Code, res.Body)
		}
	}
	if plan := readBills(t, server); len(plan.Bills) != 1 || plan.Bills[0].Weekly != nil {
		t.Fatalf("plan = %+v, want it unchanged", plan)
	}
}
