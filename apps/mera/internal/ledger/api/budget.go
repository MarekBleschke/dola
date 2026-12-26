package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

const (
	budgetPath      = monthPath + "/budget"
	budgetEntryPath = budgetPath + "/{entryId}"
)

type BudgetEntryInput struct {
	MonthInput
	EntryID string `path:"entryId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
}

type BudgetRule struct {
	Kind               string  `json:"kind" enum:"fixed,variable"`
	DefaultAmountGrosz *int64  `json:"defaultAmountGrosz" nullable:"true" minimum:"-999999999999" maximum:"999999999999" doc:"Monthly default, or the weekly rate of a weekly entry"`
	Cadence            string  `json:"cadence,omitempty" enum:"monthly,weekly" doc:"How often a fixed entry's default recurs; monthly when omitted"`
	Payday             *string `json:"payday,omitempty" enum:"monday,tuesday,wednesday,thursday,friday,saturday,sunday" doc:"Weekday on which a weekly entry recurs"`
}

// checked returns the rule in the ledger's terms, or refuses it.
func (r BudgetRule) checked() (domain.Rule, error) {
	return domain.NewRule(domain.Kind(r.Kind), r.DefaultAmountGrosz, domain.Cadence(r.Cadence), r.Payday)
}

type createBudgetEntryInput struct {
	BudgetEntryInput
	Body struct {
		Name      string `json:"name" minLength:"1" maxLength:"100"`
		Direction string `json:"direction,omitempty" enum:"income,expense" default:"expense"`
		BudgetRule
		DestinationID *string `json:"destinationId,omitempty" nullable:"true" pattern:"^[A-Za-z0-9_-]{1,64}$" doc:"Snapshot destination of an expense from the selected month, if it has one"`
	}
}

type budgetRuleInput struct {
	BudgetEntryInput
	Body BudgetRule
}

type plannedAmountInput struct {
	BudgetEntryInput
	Body struct {
		Amount *int64 `json:"plannedAmountGrosz" nullable:"true" minimum:"-999999999999" maximum:"999999999999" doc:"One-month override, or null to restore the default"`
	}
}

type budgetRecordedAmountInput struct {
	BudgetEntryInput
	saves.Key
	Body struct {
		Amount *int64 `json:"recordedAmountGrosz" nullable:"true" minimum:"-999999999999" maximum:"999999999999"`
	}
}

type budgetSuggestion struct {
	EntryID     string `json:"entryId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
	AmountGrosz int64  `json:"amountGrosz" minimum:"-999999999999" maximum:"999999999999"`
}

type confirmSuggestionsInput struct {
	MonthInput
	saves.Key
	Body struct {
		Suggestions []budgetSuggestion `json:"suggestions" nullable:"false" minItems:"1"`
	}
}

type contributionLinkInput struct {
	BudgetEntryInput
	Body struct {
		DestinationID *string `json:"destinationId" nullable:"true" pattern:"^[A-Za-z0-9_-]{1,64}$" doc:"Snapshot destination, or null for a budget expense without a destination"`
	}
}

type renameBudgetEntryInput struct {
	saves.Key
	EntryID string `path:"entryId" minLength:"1" maxLength:"100"`
	Body    renameBody
}

type budgetOrderInput struct {
	saves.Key
	Body struct {
		EntryIDs []string `json:"entryIds" minItems:"1" maxItems:"500" doc:"Budget entries in their new order; entries not listed keep their place"`
	}
}

type budgetEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	BudgetRule
	Direction            string            `json:"direction" enum:"income,expense"`
	PlannedOverrideGrosz *int64            `json:"plannedOverrideGrosz" nullable:"true"`
	PlannedAmountGrosz   *int64            `json:"plannedAmountGrosz" nullable:"true"`
	RecordedAmountGrosz  *int64            `json:"recordedAmountGrosz" nullable:"true"`
	Type                 string            `json:"type" enum:"income,expense,contribution" doc:"What the entry is in this month: an expense that goes to a snapshot item is a contribution"`
	Destination          *entryDestination `json:"destination,omitempty" doc:"Snapshot item that a contribution's amount of this month goes to"`
	FromBills            bool              `json:"fromBills,omitempty" doc:"The built-in opłaty entry: its planned and recorded amounts are what the opłaty charge in the month, and only its place can change"`
	Historical           bool              `json:"historical,omitempty" doc:"Imported entry with a rule scoped to this month"`
	PaydaysInMonth       *int              `json:"paydaysInMonth,omitempty" doc:"Paydays of a weekly entry in this month"`
	MonthlyDefaultGrosz  *int64            `json:"monthlyDefaultGrosz,omitempty" doc:"A weekly entry's rate times its paydays in this month"`
}

type entryDestination struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type budgetOutput struct {
	Body struct {
		Month   string        `json:"month"`
		Entries []budgetEntry `json:"entries" nullable:"false"`
	}
}

func registerBudget(api huma.API, receipts *saves.Receipts, budget *app.Budget) {
	huma.Register(api, huma.Operation{
		OperationID: "get-budget",
		Method:      http.MethodGet,
		Path:        budgetPath,
		Summary:     "Read a month's effective budget entries, plans and recorded amounts",
		Tags:        []string{tag},
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *MonthInput) (*budgetOutput, error) {
		month, err := budget.Month(ctx, input.Month)
		if err != nil {
			return nil, budgetProblem(err)
		}
		return toBudget(month), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "create-budget-entry",
		Method:      http.MethodPut,
		Path:        budgetEntryPath,
		Summary:     "Add a budget entry from the selected month",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *createBudgetEntryInput) (*struct{}, error) {
		rule, err := input.Body.checked()
		if err != nil {
			return nil, budgetProblem(err)
		}
		entry := domain.Entry{ID: input.EntryID, Name: input.Body.Name, Direction: domain.Direction(input.Body.Direction), Rule: rule}
		if input.Body.DestinationID != nil {
			entry.Destination = &domain.Destination{ID: *input.Body.DestinationID}
		}
		return nil, budgetProblem(budget.Add(ctx, input.Month, entry))
	})
	huma.Register(api, huma.Operation{
		OperationID: "retire-budget-entry",
		Method:      http.MethodDelete,
		Path:        budgetEntryPath,
		Summary:     "Remove a budget entry from this month onward and clear this month's amount",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *BudgetEntryInput) (*struct{}, error) {
		return nil, budgetProblem(budget.Retire(ctx, input.Month, input.EntryID))
	})
	huma.Register(api, huma.Operation{
		OperationID: "change-budget-rule",
		Method:      http.MethodPut,
		Path:        budgetEntryPath + "/rule",
		Summary:     "Set a budget entry's type and fixed default from the selected month",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *budgetRuleInput) (*struct{}, error) {
		rule, err := input.Body.checked()
		if err != nil {
			return nil, budgetProblem(err)
		}
		return nil, budgetProblem(budget.ChangeRule(ctx, input.Month, input.EntryID, rule))
	})
	huma.Register(api, huma.Operation{
		OperationID: "override-planned-amount",
		Method:      http.MethodPut,
		Path:        budgetEntryPath + "/planned-amount",
		Summary:     "Override a fixed or imported planned amount for one month",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *plannedAmountInput) (*struct{}, error) {
		return nil, budgetProblem(budget.Override(ctx, input.Month, input.EntryID, input.Body.Amount))
	})
	huma.Register(api, huma.Operation{
		OperationID: "record-budget-amount",
		Method:      http.MethodPut,
		Path:        budgetEntryPath + "/recorded-amount",
		Summary:     "Replace or clear a recorded amount for one budget entry",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *budgetRecordedAmountInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "record-budget-amount", input, func(ctx context.Context) error {
			return budgetProblem(budget.Record(ctx, input.Month, input.EntryID, input.Body.Amount))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "set-contribution-destination",
		Method:      http.MethodPut,
		Path:        budgetEntryPath + "/destination",
		Summary:     "Set a contribution destination from the selected month, moving that month's recorded amount too",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *contributionLinkInput) (*struct{}, error) {
		return nil, budgetProblem(budget.SetDestination(ctx, input.Month, input.EntryID, input.Body.DestinationID))
	})
	huma.Register(api, huma.Operation{
		OperationID: "confirm-budget-suggestions",
		Method:      http.MethodPut,
		Path:        monthPath + "/budget-suggestions",
		Summary:     "Record the selected and optionally edited suggestions together",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *confirmSuggestionsInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "confirm-budget-suggestions", input, func(ctx context.Context) error {
			return budgetProblem(budget.ConfirmSuggestions(ctx, input.Month, toConfirmed(input.Body.Suggestions)))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "rename-budget-entry",
		Method:      http.MethodPut,
		Path:        "/budget-entries/{entryId}/name",
		Summary:     "Rename a budget entry in every month",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *renameBudgetEntryInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "rename-budget-entry", input, func(ctx context.Context) error {
			return budgetProblem(budget.Rename(ctx, input.EntryID, input.Body.Name))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "order-budget-entries",
		Method:      http.MethodPut,
		Path:        "/budget-entry-order",
		Summary:     "Reorder budget entries within the places they already hold",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *budgetOrderInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "order-budget-entries", input, func(ctx context.Context) error {
			return budgetProblem(budget.Reorder(ctx, input.Body.EntryIDs))
		})
	})
}

func toConfirmed(suggestions []budgetSuggestion) []domain.ConfirmedAmount {
	confirmed := make([]domain.ConfirmedAmount, 0, len(suggestions))
	for _, suggestion := range suggestions {
		confirmed = append(confirmed, domain.ConfirmedAmount{EntryID: suggestion.EntryID, AmountGrosz: suggestion.AmountGrosz})
	}
	return confirmed
}

// toBudget returns the budget as the API gives it.
func toBudget(budget domain.Budget) *budgetOutput {
	output := new(budgetOutput)
	output.Body.Month = budget.Month
	output.Body.Entries = toBudgetEntries(budget.Entries)
	return output
}

func toBudgetEntries(entries []domain.PlannedEntry) []budgetEntry {
	rows := make([]budgetEntry, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, budgetEntry{
			ID: entry.ID, Name: entry.Name,
			BudgetRule: BudgetRule{
				Kind: string(entry.Kind), DefaultAmountGrosz: entry.DefaultAmountGrosz,
				Cadence: string(entry.Cadence()), Payday: entry.Payday,
			},
			Direction:            string(entry.Direction),
			PlannedOverrideGrosz: entry.PlannedOverrideGrosz,
			PlannedAmountGrosz:   entry.PlannedAmountGrosz,
			RecordedAmountGrosz:  entry.RecordedAmountGrosz,
			Type:                 string(entry.Type()),
			Destination:          toEntryDestination(entry.Destination),
			FromBills:            entry.ID == domain.BillsEntryID,
			Historical:           entry.Imported,
			PaydaysInMonth:       entry.PaydaysInMonth,
			MonthlyDefaultGrosz:  entry.MonthlyDefaultGrosz,
		})
	}
	return rows
}

func toEntryDestination(destination *domain.Destination) *entryDestination {
	if destination == nil {
		return nil
	}
	return &entryDestination{ID: destination.ID, Name: destination.Name}
}

func budgetProblem(err error) error {
	return problem(err, "Could not access the budget")
}
