package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	ErrBillNameEmpty     Invalid  = "An opłata needs a name"
	ErrBillCost          Invalid  = "An opłata needs a charge in at least one month"
	ErrBillsMonth        Invalid  = "Invalid month"
	ErrBillMonthRepeats  Invalid  = "Each month can be given only once"
	ErrBillMixed         Invalid  = "An opłata is paid either in chosen months or every week, not both"
	ErrBillWeekday       Invalid  = "A weekly opłata needs a day of the week"
	ErrBillLink          Invalid  = "Link an opłata to an existing Salda account or skarbonka"
	ErrBillNameTaken     Conflict = "An opłata with this name already exists"
	ErrBillExists        Conflict = "The opłata already exists"
	ErrBillUnknown       Conflict = "No opłata has this ID"
	ErrBillsOrderRepeats Invalid  = "Each opłata may appear only once"
)

// PaymentMethod says how an opłata is paid.
type PaymentMethod string

const (
	// PaidAutomatically is a standing order, direct debit or card payment.
	PaidAutomatically PaymentMethod = "automatic"
	// PaidManually is a transfer the owner makes.
	PaidManually PaymentMethod = "manual"
)

// BillCharge is what an opłata is expected to cost in one calendar month.
type BillCharge struct {
	Month       time.Month
	AmountGrosz int64
}

// BillPlan is what the owner sets on an opłata. It is either monthly, with Charges and
// perhaps a PaymentDay, or Weekly.
type BillPlan struct {
	Name string
	// Charges of a monthly opłata has at least one, each in another month.
	Charges []BillCharge
	// PaymentDay is the day of the month, 1 to 31, on which a monthly opłata is paid, if the
	// owner gave one. In a month without that day it is the last one.
	PaymentDay *int
	Weekly     *WeeklySchedule
	// LinkedItemID is the Salda item it is paid from, for information only.
	LinkedItemID *string
	// PaymentMethod is automatic unless said otherwise.
	PaymentMethod PaymentMethod
}

// checked returns the plan with its name trimmed and its charges in calendar order, or
// refuses it.
func (p BillPlan) checked() (BillPlan, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, ErrBillNameEmpty
	}
	p.PaymentMethod = cmp.Or(p.PaymentMethod, PaidAutomatically)
	if p.Weekly != nil {
		if len(p.Charges) > 0 || p.PaymentDay != nil {
			return p, ErrBillMixed
		}
		weekly, err := p.Weekly.checked()
		p.Weekly = &weekly
		return p, err
	}
	if len(p.Charges) == 0 {
		return p, ErrBillCost
	}
	p.Charges = slices.SortedFunc(slices.Values(p.Charges), func(a, b BillCharge) int { return cmp.Compare(a.Month, b.Month) })
	for i := 1; i < len(p.Charges); i++ {
		if p.Charges[i-1].Month == p.Charges[i].Month {
			return p, ErrBillMonthRepeats
		}
	}
	return p, nil
}

// chargeIn returns what the opłata charges in the month that starts on first and, for a weekly
// one, in how many payments. Both are nil when it isn't paid in that month.
func (p BillPlan) chargeIn(first time.Time) (chargeGrosz *int64, payments *int) {
	if p.Weekly != nil {
		return p.Weekly.chargeIn(first)
	}
	for _, charge := range p.Charges {
		if charge.Month == first.Month() {
			return &charge.AmountGrosz, nil
		}
	}
	return nil, nil
}

// firstPayment returns the first payment in the month that starts on first, if there is one.
func (p BillPlan) firstPayment(first time.Time) (Payment, bool) {
	charge, _ := p.chargeIn(first)
	if charge == nil {
		return Payment{}, false
	}
	payment := Payment{Month: first.Format(monthFormat), AmountGrosz: *charge}
	switch {
	case p.Weekly != nil:
		payment.Day, payment.AmountGrosz = new(firstOn(first, p.Weekly.Weekday)), p.Weekly.AmountGrosz
	case p.PaymentDay != nil:
		payment.Day = new(min(*p.PaymentDay, daysIn(first)))
	}
	return payment, true
}

// annualGrosz returns what the opłata charges in a calendar year.
func (p BillPlan) annualGrosz(year int) (sum int64) {
	for month := time.January; month <= time.December; month++ {
		if charge, _ := p.chargeIn(firstOf(year, month)); charge != nil {
			sum += *charge
		}
	}
	return sum
}

// SaldaItem is what Opłaty knows of an item of Salda, which another module owns.
type SaldaItem struct {
	ID          string
	Name        string
	Kind        string
	RetiredFrom *string // YYYY-MM
}

// linkable says whether an opłata can be paid from the item: an account or a
// skarbonka. A retired item still is, so retiring it keeps the link.
func (i *SaldaItem) linkable() bool {
	return i != nil && (i.Kind == "account" || i.Kind == "fund")
}

func (i *SaldaItem) retiredIn(month string) bool {
	return i != nil && i.RetiredFrom != nil && *i.RetiredFrom <= month
}

// Bill is one opłata.
type Bill struct {
	ID string
	BillPlan
	// LinkedItem is the item LinkedItemID names, if Salda has it.
	LinkedItem *SaldaItem
	Position   int64
}

// Bills are all the opłaty, in their order.
type Bills []Bill

// Add checks a new opłata and returns it as it is to be stored, after the others.
// linked is the Salda item its plan names, or nil when there is none.
func (b Bills) Add(id string, plan BillPlan, linked *SaldaItem) (Bill, error) {
	bill, err := b.planned(Bill{ID: id}, plan, linked)
	if err != nil {
		return Bill{}, err
	}
	if b.index(id) >= 0 {
		return Bill{}, ErrBillExists
	}
	return bill, nil
}

// ChangePlan returns the opłata with its new plan. linked is as in Add.
func (b Bills) ChangePlan(id string, plan BillPlan, linked *SaldaItem) (Bill, error) {
	bill, err := b.planned(Bill{ID: id}, plan, linked)
	if err != nil {
		return Bill{}, err
	}
	existing, err := b.Find(id)
	bill.Position = existing.Position
	return bill, err
}

func (b Bills) planned(bill Bill, plan BillPlan, linked *SaldaItem) (Bill, error) {
	plan, err := plan.checked()
	if err != nil {
		return Bill{}, err
	}
	if slices.ContainsFunc(b, func(other Bill) bool { return other.ID != bill.ID && sameName(other.Name, plan.Name) }) {
		return Bill{}, ErrBillNameTaken
	}
	if plan.LinkedItemID != nil && !linked.linkable() {
		return Bill{}, ErrBillLink
	}
	bill.BillPlan, bill.LinkedItem = plan, linked
	return bill, nil
}

// Find returns the opłata with this ID.
func (b Bills) Find(id string) (Bill, error) {
	at := b.index(id)
	if at < 0 {
		return Bill{}, ErrBillUnknown
	}
	return b[at], nil
}

func (b Bills) index(id string) int {
	return slices.IndexFunc(b, func(bill Bill) bool { return bill.ID == id })
}

// Reorder returns the new places of the listed opłaty. The others keep theirs.
func (b Bills) Reorder(ids []string) ([]Place, error) {
	places := make([]Place, 0, len(b))
	for _, bill := range b {
		places = append(places, Place{bill.ID, bill.Position})
	}
	return reorder(places, ids, ErrBillsOrderRepeats, ErrBillUnknown)
}

// BillsPlan is the opłaty as they stand in one month.
type BillsPlan struct {
	Month string
	Bills []BillInMonth
	// AmountDueGrosz is what all the opłaty charge in the month.
	AmountDueGrosz int64
	// ManualAmountDueGrosz is the part of it that is paid manually.
	ManualAmountDueGrosz int64
	// MonthlyAverageGrosz is the year's charges over 12, rounded to whole złoty.
	MonthlyAverageGrosz int64
}

// BillInMonth is an opłata with what it costs in the month.
type BillInMonth struct {
	Bill
	// ChargeGrosz is the charge in the month, if it has one.
	ChargeGrosz *int64
	// PaymentsInMonth is how many weekly amounts the charge of a weekly opłata adds up.
	PaymentsInMonth *int
	// NextPayment is the first payment after the month.
	NextPayment       Payment
	LinkedItemRetired bool
}

// Payment is one payment in the month of a certain year.
type Payment struct {
	Month string // YYYY-MM
	// Day is the day of that month, if it is known.
	Day         *int
	AmountGrosz int64
}

// Date returns the payment's day as YYYY-MM-DD, or nil when it isn't known.
func (p Payment) Date() *string {
	if p.Day == nil {
		return nil
	}
	return new(fmt.Sprintf("%s-%02d", p.Month, *p.Day))
}

// ParseMonth returns the first day of a month, or refuses one that never happened.
func ParseMonth(month string) (time.Time, error) {
	first, err := time.Parse(monthFormat, month)
	if err != nil || first.Year() == 0 {
		return time.Time{}, ErrBillsMonth
	}
	return first, nil
}

const monthFormat = "2006-01"

// PlanBills works out the month that a day is in.
func PlanBills(day time.Time, bills Bills) BillsPlan {
	plan := BillsPlan{Month: day.Format(monthFormat)}
	var annual int64
	for _, bill := range bills {
		row := bill.inMonth(day)
		row.LinkedItemRetired = bill.LinkedItem.retiredIn(plan.Month)
		plan.Bills = append(plan.Bills, row)
		annual += bill.annualGrosz(day.Year())
		if row.ChargeGrosz == nil {
			continue
		}
		plan.AmountDueGrosz += *row.ChargeGrosz
		if bill.PaymentMethod == PaidManually {
			plan.ManualAmountDueGrosz += *row.ChargeGrosz
		}
	}
	plan.MonthlyAverageGrosz = monthlyAverage(annual)
	return plan
}

func (b Bill) inMonth(day time.Time) BillInMonth {
	row := BillInMonth{Bill: b}
	first := firstOf(day.Year(), day.Month())
	row.ChargeGrosz, row.PaymentsInMonth = b.chargeIn(first)
	for after := 1; after <= 12; after++ {
		if payment, ok := b.firstPayment(first.AddDate(0, after, 0)); ok {
			row.NextPayment = payment
			break
		}
	}
	return row
}

// monthlyAverage spreads a year's charges over 12 months, rounded to the nearest whole złoty.
func monthlyAverage(annualGrosz int64) int64 {
	const zlotyAMonth = 12 * 100
	return (annualGrosz + zlotyAMonth/2) / zlotyAMonth * 100
}
