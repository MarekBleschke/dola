package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

const billPath = "/bills/{billId}"

type orderBillsInput struct {
	saves.Key
	Body struct {
		ItemIDs []string `json:"itemIds" minItems:"1" maxItems:"500" doc:"Opłaty in their new order; opłaty not listed keep their place"`
	}
}

type BillKey struct {
	saves.Key
	BillID string `path:"billId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
}

type BillCharge struct {
	Month       int   `json:"month" minimum:"1" maximum:"12" doc:"Calendar month"`
	AmountGrosz int64 `json:"amountGrosz" minimum:"0" maximum:"999999999999"`
}

// WeeklySchedule is how a weekly opłata is paid.
type WeeklySchedule struct {
	Weekday     string `json:"weekday" enum:"monday,tuesday,wednesday,thursday,friday,saturday,sunday"`
	AmountGrosz int64  `json:"amountGrosz" minimum:"0" maximum:"999999999999" doc:"The weekly amount, paid on every such weekday of the months"`
	Months      []int  `json:"months" nullable:"false" minItems:"1" maxItems:"12" minimum:"1" maximum:"12" doc:"The calendar months it runs in, each at most once"`
}

type billsInput struct {
	Month string `query:"month" pattern:"^[0-9]{4}-(0[1-9]|1[0-2])$" doc:"Calendar month in YYYY-MM format; the current one when omitted"`
}

// BillPlan is what the owner sets on an opłata: either charges or weekly, never both.
type BillPlan struct {
	Name          string          `json:"name" minLength:"1" maxLength:"100"`
	Charges       []BillCharge    `json:"charges,omitempty" required:"false" nullable:"false" minItems:"1" maxItems:"12" doc:"For a monthly opłata: the expected charge in each calendar month it is paid, each month at most once"`
	PaymentDay    *int            `json:"paymentDay,omitempty" required:"false" minimum:"1" maximum:"31" doc:"For a monthly opłata: the day of the month it is paid, for information only. The last day of a month without it"`
	Weekly        *WeeklySchedule `json:"weekly,omitempty" required:"false" doc:"For an opłata paid every week"`
	LinkedItemID  *string         `json:"linkedItemId,omitempty" required:"false" pattern:"^[A-Za-z0-9_-]{1,64}$" doc:"The Salda account or skarbonka it is paid from, for information only"`
	PaymentMethod string          `json:"paymentMethod,omitempty" required:"false" enum:"automatic,manual" default:"automatic" doc:"Automatic (standing order, direct debit or card) or manual (a transfer the owner makes)"`
}

type addBillInput struct {
	saves.Key
	Body struct {
		ID string `json:"id" pattern:"^[A-Za-z0-9_-]{1,64}$" doc:"The new opłata's ID, chosen by the client"`
		BillPlan
	}
}

type changeBillInput struct {
	BillKey
	Body BillPlan
}

type bill struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Charges           []BillCharge    `json:"charges" nullable:"false" doc:"In calendar order. None for a weekly opłata"`
	PaymentDay        *int            `json:"paymentDay" nullable:"true" doc:"The day of the month a monthly opłata is paid, if known"`
	Weekly            *WeeklySchedule `json:"weekly,omitempty" doc:"Only for a weekly opłata, with its months in calendar order"`
	ChargeGrosz       *int64          `json:"chargeGrosz" nullable:"true" doc:"The charge in the month, if any"`
	PaymentsInMonth   *int            `json:"paymentsInMonth" nullable:"true" doc:"How many weekly amounts the month's charge of a weekly opłata adds up"`
	NextPayment       billPayment     `json:"nextPayment" doc:"The first payment after the month"`
	LinkedItemID      *string         `json:"linkedItemId" nullable:"true" doc:"The linked Salda account or skarbonka"`
	LinkedItemName    *string         `json:"linkedItemName" nullable:"true" doc:"Name of the linked item"`
	LinkedItemRetired bool            `json:"linkedItemRetired" doc:"Whether the linked item is retired as of the month"`
	PaymentMethod     string          `json:"paymentMethod" enum:"automatic,manual"`
}

type billPayment struct {
	Month       string  `json:"month" doc:"Calendar month in YYYY-MM format"`
	Date        *string `json:"date" nullable:"true" doc:"The day in YYYY-MM-DD format, if known"`
	AmountGrosz int64   `json:"amountGrosz" doc:"The charge or, for a weekly opłata, the weekly amount"`
}

type billsOutput struct {
	Body struct {
		Month                string `json:"month" doc:"The calendar month the amounts are for"`
		Bills                []bill `json:"bills" nullable:"false"`
		AmountDueGrosz       int64  `json:"amountDueGrosz" doc:"Sum of the month's charges"`
		ManualAmountDueGrosz int64  `json:"manualAmountDueGrosz" doc:"The part of the month's charges that is paid manually"`
		MonthlyAverageGrosz  int64  `json:"monthlyAverageGrosz" doc:"The charges of the month's whole calendar year over 12, rounded to whole złoty"`
	}
}

func registerBills(api huma.API, receipts *saves.Receipts, bills *app.Bills) {
	huma.Register(api, huma.Operation{
		OperationID: "get-bills",
		Method:      http.MethodGet,
		Path:        "/bills",
		Summary:     "Read the opłaty with what they charge in a month",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *billsInput) (*billsOutput, error) {
		var plan domain.BillsPlan
		var err error
		if input.Month == "" {
			plan, err = bills.CurrentPlan(ctx)
		} else {
			plan, err = bills.Plan(ctx, input.Month)
		}
		if err != nil {
			return nil, billsProblem(err)
		}
		return toBills(plan), nil
	})
	huma.Register(api, huma.Operation{
		OperationID:   "add-bill",
		Method:        http.MethodPost,
		Path:          "/bills",
		Summary:       "Add an opłata, after the others",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *addBillInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "add-bill", input, func(ctx context.Context) error {
			return billsProblem(bills.Add(ctx, input.Body.ID, input.Body.BillPlan.toDomain()))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID:   "change-bill",
		Method:        http.MethodPut,
		Path:          billPath,
		Summary:       "Overwrite an opłata's name, schedule, payment method and link",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *changeBillInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "change-bill", input, func(ctx context.Context) error {
			return billsProblem(bills.ChangePlan(ctx, input.BillID, input.Body.toDomain()))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "order-bills",
		Method:      http.MethodPut,
		Path:        "/bill-order",
		Summary:     "Reorder opłaty within the places they already hold",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *orderBillsInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "order-bills", input, func(ctx context.Context) error {
			return billsProblem(bills.Reorder(ctx, input.Body.ItemIDs))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "delete-bill",
		Method:      http.MethodDelete,
		Path:        billPath,
		Summary:     "Delete an opłata for good",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *BillKey) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "delete-bill", input, func(ctx context.Context) error {
			return billsProblem(bills.Delete(ctx, input.BillID))
		})
	})
}

func (p BillPlan) toDomain() domain.BillPlan {
	plan := domain.BillPlan{
		Name:          p.Name,
		PaymentDay:    p.PaymentDay,
		LinkedItemID:  p.LinkedItemID,
		PaymentMethod: domain.PaymentMethod(p.PaymentMethod),
	}
	for _, charge := range p.Charges {
		plan.Charges = append(plan.Charges, domain.BillCharge{Month: time.Month(charge.Month), AmountGrosz: charge.AmountGrosz})
	}
	if p.Weekly != nil {
		plan.Weekly = &domain.WeeklySchedule{Weekday: domain.Weekday(p.Weekly.Weekday), AmountGrosz: p.Weekly.AmountGrosz}
		for _, month := range p.Weekly.Months {
			plan.Weekly.Months = append(plan.Weekly.Months, time.Month(month))
		}
	}
	return plan
}

func toBills(plan domain.BillsPlan) *billsOutput {
	output := new(billsOutput)
	output.Body.Month = plan.Month
	output.Body.Bills = make([]bill, 0, len(plan.Bills))
	for _, row := range plan.Bills {
		output.Body.Bills = append(output.Body.Bills, toBill(row))
	}
	output.Body.AmountDueGrosz = plan.AmountDueGrosz
	output.Body.ManualAmountDueGrosz = plan.ManualAmountDueGrosz
	output.Body.MonthlyAverageGrosz = plan.MonthlyAverageGrosz
	return output
}

func toBill(row domain.BillInMonth) bill {
	output := bill{
		ID:                row.ID,
		Name:              row.Name,
		Charges:           make([]BillCharge, 0, len(row.Charges)),
		PaymentDay:        row.PaymentDay,
		ChargeGrosz:       row.ChargeGrosz,
		PaymentsInMonth:   row.PaymentsInMonth,
		NextPayment:       billPayment{Month: row.NextPayment.Month, Date: row.NextPayment.Date(), AmountGrosz: row.NextPayment.AmountGrosz},
		LinkedItemRetired: row.LinkedItemRetired,
		PaymentMethod:     string(row.PaymentMethod),
	}
	for _, charge := range row.Charges {
		output.Charges = append(output.Charges, BillCharge{Month: int(charge.Month), AmountGrosz: charge.AmountGrosz})
	}
	if row.Weekly != nil {
		output.Weekly = &WeeklySchedule{Weekday: string(row.Weekly.Weekday), AmountGrosz: row.Weekly.AmountGrosz}
		for _, month := range row.Weekly.Months {
			output.Weekly.Months = append(output.Weekly.Months, int(month))
		}
	}
	if row.LinkedItem != nil {
		output.LinkedItemID, output.LinkedItemName = &row.LinkedItem.ID, &row.LinkedItem.Name
	}
	return output
}

func billsProblem(err error) error {
	return problem(err, "Could not read or save the opłaty")
}
