package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

type FWNYearInput struct {
	Year int `path:"year" minimum:"1" maximum:"9999"`
}

type renameFWNExpenseInput struct {
	FWNYearInput
	saves.Key
	ExpenseID string `path:"expenseId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
	Body      struct {
		Name string `json:"name" minLength:"1" maxLength:"100" doc:"The new name, in this year's plan only"`
	}
}

type addFWNExpenseInput struct {
	FWNYearInput
	saves.Key
	ExpenseID string `path:"expenseId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
	Body      struct {
		Kind        string `json:"kind" enum:"recurring,one-off" doc:"Recurring, with an annual cost, or one-off, with a cost in this year"`
		Name        string `json:"name" minLength:"1" maxLength:"100"`
		AmountGrosz int64  `json:"amountGrosz" minimum:"0" maximum:"999999999999" doc:"Annual cost of a recurring expense, or the cost of a one-off expense, in grosz"`
	}
}

type setFWNAmountInput struct {
	FWNYearInput
	saves.Key
	ExpenseID string `path:"expenseId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
	Body      struct {
		AmountGrosz int64 `json:"amountGrosz" minimum:"0" maximum:"999999999999" doc:"Annual cost of a recurring expense, or the cost of a one-off expense, in grosz"`
	}
}

type deleteFWNExpenseInput struct {
	FWNYearInput
	saves.Key
	ExpenseID string `path:"expenseId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
}

type orderFWNExpensesInput struct {
	FWNYearInput
	saves.Key
	Body struct {
		ExpenseIDs []string `json:"expenseIds" minItems:"1" maxItems:"500" doc:"The year's expenses in their new order; expenses not listed keep their place"`
	}
}

type copyFWNInput struct {
	FWNYearInput
	saves.Key
	SourceYear int `path:"sourceYear" minimum:"1" maximum:"9999"`
}

type fwnExpense struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AmountGrosz int64  `json:"amountGrosz" doc:"Annual cost of a recurring expense, or the cost of a one-off expense, in grosz"`
}

type fwnOutput struct {
	Body struct {
		Year                    int          `json:"year"`
		RecurringExpenses       []fwnExpense `json:"recurringExpenses" nullable:"false"`
		OneOffExpenses          []fwnExpense `json:"oneOffExpenses" nullable:"false"`
		AnnualCostsGrosz        int64        `json:"annualCostsGrosz" doc:"Annual costs of recurring expenses plus one-off costs"`
		SuggestedMonthlyGrosz   int64        `json:"suggestedMonthlyGrosz" doc:"Annual costs divided by 12, rounded down"`
		RecurringInPreviousYear bool         `json:"recurringInPreviousYear" doc:"Whether the previous year's plan has recurring expenses to copy"`
	}
}

func registerFWN(api huma.API, receipts *saves.Receipts, fwn *app.FWN) {
	huma.Register(api, huma.Operation{
		OperationID: "get-fwn-plan",
		Method:      http.MethodGet,
		Path:        "/fwn/{year}",
		Summary:     "Read an annual FWN plan and monthly contribution suggestion",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *FWNYearInput) (*fwnOutput, error) {
		plan, err := fwn.Plan(ctx, input.Year)
		if err != nil {
			return nil, fwnProblem(err)
		}
		return toFWN(plan), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "add-fwn-expense",
		Method:      http.MethodPut,
		Path:        "/fwn/{year}/expenses/{expenseId}",
		Summary:     "Add an expense to an annual FWN plan, after its other expenses",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *addFWNExpenseInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "add-fwn-expense", input, func(ctx context.Context) error {
			return fwnProblem(fwn.Add(ctx, input.Year, domain.FWNExpense{
				ID:          input.ExpenseID,
				Kind:        domain.FWNKind(input.Body.Kind),
				Name:        input.Body.Name,
				AmountGrosz: input.Body.AmountGrosz,
			}))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "rename-fwn-expense",
		Method:      http.MethodPut,
		Path:        "/fwn/{year}/expenses/{expenseId}/name",
		Summary:     "Rename an expense in one year's FWN plan",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *renameFWNExpenseInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "rename-fwn-expense", input, func(ctx context.Context) error {
			return fwnProblem(fwn.Rename(ctx, input.Year, input.ExpenseID, input.Body.Name))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "set-fwn-expense-amount",
		Method:      http.MethodPut,
		Path:        "/fwn/{year}/expenses/{expenseId}/amount",
		Summary:     "Set the annual cost of a recurring FWN expense, or the cost of a one-off expense",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *setFWNAmountInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "set-fwn-expense-amount", input, func(ctx context.Context) error {
			return fwnProblem(fwn.SetAmount(ctx, input.Year, input.ExpenseID, input.Body.AmountGrosz))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "delete-fwn-expense",
		Method:      http.MethodDelete,
		Path:        "/fwn/{year}/expenses/{expenseId}",
		Summary:     "Delete an expense from one year's FWN plan",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *deleteFWNExpenseInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "delete-fwn-expense", input, func(ctx context.Context) error {
			return fwnProblem(fwn.Delete(ctx, input.Year, input.ExpenseID))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "order-fwn-expenses",
		Method:      http.MethodPut,
		Path:        "/fwn/{year}/expense-order",
		Summary:     "Reorder a year's FWN expenses within the places they already hold",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *orderFWNExpensesInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "order-fwn-expenses", input, func(ctx context.Context) error {
			return fwnProblem(fwn.Reorder(ctx, input.Year, input.Body.ExpenseIDs))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "copy-fwn-recurring",
		Method:      http.MethodPost,
		Path:        "/fwn/{year}/copy-recurring/{sourceYear}",
		Summary:     "Copy recurring FWN expenses from another year",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *copyFWNInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "copy-fwn-recurring", input, func(ctx context.Context) error {
			return fwnProblem(fwn.CopyRecurring(ctx, input.SourceYear, input.Year))
		})
	})
}

func toFWN(plan domain.FWNPlan) *fwnOutput {
	output := new(fwnOutput)
	output.Body.Year = plan.Year
	output.Body.RecurringExpenses = toFWNExpenses(plan.Recurring)
	output.Body.OneOffExpenses = toFWNExpenses(plan.OneOff)
	output.Body.AnnualCostsGrosz = plan.AnnualCostsGrosz
	output.Body.SuggestedMonthlyGrosz = plan.SuggestedMonthlyGrosz
	output.Body.RecurringInPreviousYear = plan.RecurringInPreviousYear
	return output
}

func toFWNExpenses(expenses []domain.FWNExpense) []fwnExpense {
	rows := make([]fwnExpense, 0, len(expenses))
	for _, expense := range expenses {
		rows = append(rows, fwnExpense{ID: expense.ID, Name: expense.Name, AmountGrosz: expense.AmountGrosz})
	}
	return rows
}

func fwnProblem(err error) error {
	return problem(err, "Could not read or save the FWN plan")
}
