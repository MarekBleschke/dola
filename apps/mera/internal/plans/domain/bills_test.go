package domain_test

import (
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
)

func charged(name string, charges ...domain.BillCharge) domain.BillPlan {
	return domain.BillPlan{Name: name, Charges: charges}
}

func TestTheMonthlyAverageIsRoundedOnceToWholeZłoty(t *testing.T) {
	for annualGrosz, want := range map[int64]int64{0: 0, 599: 0, 600: 100, 1200: 100, 1799: 100, 1800: 200, 100004: 8300} {
		// Split over two opłaty, which aren't rounded on their own.
		plan := domain.PlanBills(time.Date(2027, time.March, 31, 0, 0, 0, 0, time.UTC), domain.Bills{
			{BillPlan: charged("A", domain.BillCharge{Month: time.March, AmountGrosz: annualGrosz / 2})},
			{BillPlan: charged("B", domain.BillCharge{Month: time.April, AmountGrosz: annualGrosz - annualGrosz/2})},
		})
		if plan.MonthlyAverageGrosz != want {
			t.Errorf("%d a year = %d a month, want %d", annualGrosz, plan.MonthlyAverageGrosz, want)
		}
	}
}

func TestTheNextPaymentComesAfterTheMonth(t *testing.T) {
	bills := domain.Bills{{BillPlan: charged("OC", domain.BillCharge{Month: time.January, AmountGrosz: 1}, domain.BillCharge{Month: time.March, AmountGrosz: 3})}}
	for day, want := range map[time.Time]domain.Payment{
		// The last day of a long month doesn't skip a short one.
		time.Date(2027, time.January, 31, 0, 0, 0, 0, time.UTC): {Month: "2027-03", AmountGrosz: 3},
		time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC):    {Month: "2028-01", AmountGrosz: 1},
		time.Date(2027, time.December, 5, 0, 0, 0, 0, time.UTC): {Month: "2028-01", AmountGrosz: 1},
	} {
		requireEqual(t, domain.PlanBills(day, bills).Bills[0].NextPayment, want)
	}
}

func TestABillsLinkedItemIsRetiredFromItsMonthOn(t *testing.T) {
	bill := domain.Bill{LinkedItem: &domain.SaldaItem{RetiredFrom: new("2027-03")}}
	for month, want := range map[time.Month]bool{time.February: false, time.March: true, time.April: true} {
		plan := domain.PlanBills(time.Date(2027, month, 1, 0, 0, 0, 0, time.UTC), domain.Bills{bill})
		if got := plan.Bills[0].LinkedItemRetired; got != want {
			t.Errorf("in %s retired = %v, want %v", month, got, want)
		}
	}
}

func TestBillChangesReturnTheBillToStore(t *testing.T) {
	bills := domain.Bills{{ID: "power", BillPlan: charged("Prąd", domain.BillCharge{Month: time.May, AmountGrosz: 100}), Position: 4}}
	march, january := domain.BillCharge{Month: time.March, AmountGrosz: 2}, domain.BillCharge{Month: time.January, AmountGrosz: 1}
	water, err := bills.Add("water", charged(" Woda ", march, january), nil)
	requireEqual(t, err, nil)
	requireEqual(t, water, domain.Bill{ID: "water", BillPlan: domain.BillPlan{Name: "Woda",
		Charges: []domain.BillCharge{january, march}, PaymentMethod: domain.PaidAutomatically}})

	retired := &domain.SaldaItem{ID: "old", Kind: "fund", RetiredFrom: new("2020-01")}
	linked := charged("PRĄD", domain.BillCharge{Month: time.May, AmountGrosz: 200})
	linked.LinkedItemID, linked.PaymentMethod = new("old"), domain.PaidManually
	power, err := bills.ChangePlan("power", linked, retired)
	requireEqual(t, err, nil)
	requireEqual(t, power, domain.Bill{ID: "power", BillPlan: linked, LinkedItem: retired, Position: 4})
}

func TestBillsRefuseWhatDoesNotFitTheList(t *testing.T) {
	bills := domain.Bills{{ID: "power", BillPlan: charged("Prąd", domain.BillCharge{Month: time.May, AmountGrosz: 100})}, {ID: "gas", BillPlan: charged("Gaz", domain.BillCharge{Month: time.May, AmountGrosz: 100})}}
	linked := charged("X", domain.BillCharge{Month: time.May, AmountGrosz: 1})
	linked.LinkedItemID = new("item")
	requireRefusals(t, map[string]struct{ got, want error }{
		"blank name":           {refusal(bills.Add("x", charged("  ", domain.BillCharge{Month: time.May, AmountGrosz: 1}), nil)), domain.ErrBillNameEmpty},
		"no cost":              {refusal(bills.Add("x", charged("X"), nil)), domain.ErrBillCost},
		"a month twice":        {refusal(bills.Add("x", charged("X", domain.BillCharge{Month: time.March}, domain.BillCharge{Month: time.March}), nil)), domain.ErrBillMonthRepeats},
		"taken name":           {refusal(bills.Add("x", charged(" PRĄD ", domain.BillCharge{Month: time.May, AmountGrosz: 1}), nil)), domain.ErrBillNameTaken},
		"taken ID":             {refusal(bills.Add("power", charged("X", domain.BillCharge{Month: time.May, AmountGrosz: 1}), nil)), domain.ErrBillExists},
		"link to nothing":      {refusal(bills.Add("x", linked, nil)), domain.ErrBillLink},
		"link to a deposit":    {refusal(bills.ChangePlan("gas", linked, &domain.SaldaItem{Kind: "deposit"})), domain.ErrBillLink},
		"change to taken name": {refusal(bills.ChangePlan("gas", charged("prąd", domain.BillCharge{Month: time.May, AmountGrosz: 1}), nil)), domain.ErrBillNameTaken},
		"change unknown":       {refusal(bills.ChangePlan("x", charged("X", domain.BillCharge{Month: time.May, AmountGrosz: 1}), nil)), domain.ErrBillUnknown},
		"order repeats":        {refusal(bills.Reorder([]string{"gas", "gas"})), domain.ErrBillsOrderRepeats},
		"order with unknown":   {refusal(bills.Reorder([]string{"gas", "x"})), domain.ErrBillUnknown},
	})
}

func weekly(weekday domain.Weekday, amountGrosz int64, months ...time.Month) domain.BillPlan {
	return domain.BillPlan{Weekly: &domain.WeeklySchedule{Weekday: weekday, AmountGrosz: amountGrosz, Months: months}}
}

var wholeYear = []time.Month{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}

func TestAWeeklyBillsAverageCountsTheWeekdaysOfTheYearLookedAt(t *testing.T) {
	bills := domain.Bills{{BillPlan: weekly("saturday", 1200, wholeYear...)}}
	// 2027 has 52 Saturdays. 2028, a leap year that starts on one, has 53.
	for year, want := range map[int]int64{2027: 5200, 2028: 5300} {
		if got := domain.PlanBills(time.Date(year, time.June, 15, 0, 0, 0, 0, time.UTC), bills).MonthlyAverageGrosz; got != want {
			t.Errorf("%d: average = %d, want %d", year, got, want)
		}
	}
}

func TestAWeeklyBillCountsEveryWeekdayOfTheMonth(t *testing.T) {
	for name, tt := range map[string]struct {
		weekday  domain.Weekday
		year     int
		month    time.Month
		payments int
	}{
		"on the first and the 29th":  {"friday", 2027, time.January, 5},
		"on the last day":            {"sunday", 2027, time.January, 5},
		"first on the 4th":           {"monday", 2027, time.January, 4},
		"a February of four weeks":   {"monday", 2027, time.February, 4},
		"a leap day":                 {"tuesday", 2028, time.February, 5},
		"the day after the leap day": {"wednesday", 2028, time.February, 4},
	} {
		row := domain.PlanBills(time.Date(tt.year, tt.month, 20, 0, 0, 0, 0, time.UTC), domain.Bills{{BillPlan: weekly(tt.weekday, 100, tt.month)}}).Bills[0]
		if *row.PaymentsInMonth != tt.payments || *row.ChargeGrosz != int64(tt.payments)*100 {
			t.Errorf("%s: %d payments of %d in all, want %d", name, *row.PaymentsInMonth, *row.ChargeGrosz, tt.payments)
		}
	}
}

func TestTheNextPaymentHasItsDateWhenKnown(t *testing.T) {
	onDay := func(day int, charges ...domain.BillCharge) domain.BillPlan {
		return domain.BillPlan{Charges: charges, PaymentDay: &day}
	}
	february, april := domain.BillCharge{Month: time.February, AmountGrosz: 2}, domain.BillCharge{Month: time.April, AmountGrosz: 4}
	for name, tt := range map[string]struct {
		plan  domain.BillPlan
		month string
		want  string
		grosz int64
	}{
		"a day the month has":              {onDay(10, february), "2027-01", "2027-02-10", 2},
		"the last day of February":         {onDay(31, february), "2027-01", "2027-02-28", 2},
		"the last day of a leap February":  {onDay(30, february), "2028-01", "2028-02-29", 2},
		"the last day of April":            {onDay(31, february, april), "2027-02", "2027-04-30", 4},
		"across the end of the year":       {onDay(5, february), "2027-02", "2028-02-05", 2},
		"weekly":                           {weekly("saturday", 50, wholeYear...), "2027-01", "2027-02-06", 50},
		"weekly after a pause":             {weekly("wednesday", 50, time.June, time.September), "2027-06", "2027-09-01", 50},
		"weekly across the end of a year":  {weekly("saturday", 50, wholeYear...), "2027-12", "2028-01-01", 50},
		"weekly, only in the month itself": {weekly("sunday", 50, time.March), "2027-03", "2028-03-05", 50},
	} {
		first, err := domain.ParseMonth(tt.month)
		requireEqual(t, err, nil)
		next := domain.PlanBills(first, domain.Bills{{BillPlan: tt.plan}}).Bills[0].NextPayment
		if date := next.Date(); date == nil || *date != tt.want || next.AmountGrosz != tt.grosz {
			t.Errorf("%s: next = %+v, want %s and %d", name, next, tt.want, tt.grosz)
		}
	}
}

func TestAScheduleIsMonthlyOrWeeklyAndSaysWhen(t *testing.T) {
	mixed, dayAndWeekly := weekly("monday", 1, time.May), weekly("monday", 1, time.May)
	mixed.Charges, dayAndWeekly.PaymentDay = []domain.BillCharge{{Month: time.May, AmountGrosz: 1}}, new(5)
	for name, tt := range map[string]struct {
		plan domain.BillPlan
		want error
	}{
		"charges and weekly": {mixed, domain.ErrBillMixed},
		"a day and weekly":   {dayAndWeekly, domain.ErrBillMixed},
		"no months":          {weekly("monday", 1), domain.ErrBillCost},
		"a month twice":      {weekly("monday", 1, time.May, time.May), domain.ErrBillMonthRepeats},
		"no such weekday":    {weekly("someday", 1, time.May), domain.ErrBillWeekday},
	} {
		tt.plan.Name = "X"
		if _, err := (domain.Bills{}).Add("x", tt.plan, nil); err != tt.want {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
}
