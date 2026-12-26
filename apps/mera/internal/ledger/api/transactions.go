package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

const transactionPath = itemPath + "/transactions/{transactionId}"

type TransactionKey struct {
	SnapshotItemID
	TransactionID string `path:"transactionId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
	saves.Key
}

type transactionInput struct {
	TransactionKey
	Body struct {
		AmountGrosz int64  `json:"amountGrosz" minimum:"-999999999999" maximum:"999999999999" doc:"Signed PLN amount in grosz, not zero. A negative one lowers the balance, which for a debt is a repayment"`
		Day         string `json:"day" format:"date"`
		Description string `json:"description,omitempty" doc:"Up to 500 characters after trimming, or empty"`
		OtherItemID string `json:"otherItemId,omitempty" pattern:"^[A-Za-z0-9_-]{1,64}$" doc:"Item that gets the other transaction of a pair. Its balance changes the opposite way, as in a transfer, or the same way when one of the two is a debt, or when it is an account or a term deposit that backs this skarbonka"`
	}
}

type transactionEditInput struct {
	TransactionKey
	Body struct {
		AmountGrosz *int64  `json:"amountGrosz,omitempty" minimum:"-999999999999" maximum:"999999999999" doc:"Signed PLN amount in grosz. Only an opening transaction can be zero"`
		Day         *string `json:"day,omitempty" format:"date" doc:"A day of another month moves the transaction there"`
		Description *string `json:"description,omitempty" doc:"Up to 500 characters after trimming, or empty to clear it"`
	}
}

type contributionEditInput struct {
	MonthInput
	SnapshotItemID
	EntryID string `path:"entryId" pattern:"^[A-Za-z0-9_-]{1,64}$"`
	saves.Key
	Body struct {
		AmountGrosz *int64  `json:"amountGrosz,omitempty" minimum:"-999999999999" maximum:"999999999999" doc:"Signed PLN amount in grosz, which becomes the recorded amount in the budget"`
		Day         *string `json:"day,omitempty" format:"date" doc:"A day of the same month"`
		Description *string `json:"description,omitempty" doc:"Up to 500 characters after trimming, or empty to clear it"`
	}
}

type setAmountInput struct {
	MonthInput
	SnapshotItemID
	saves.Key
	Body struct {
		TransactionID string `json:"transactionId" pattern:"^[A-Za-z0-9_-]{1,64}$" doc:"Client-assigned ID of the transaction that records the difference"`
		BalanceGrosz  int64  `json:"balanceGrosz" minimum:"-999999999999" maximum:"999999999999" doc:"Balance in PLN grosz that the item should have at the end of the month"`
		Day           string `json:"day" format:"date" doc:"Day of the transaction, in this month or an earlier one"`
		Description   string `json:"description,omitempty" doc:"Up to 500 characters after trimming, or empty"`
	}
}

func registerTransactions(api huma.API, receipts *saves.Receipts, salda *app.Salda) {
	huma.Register(api, huma.Operation{
		OperationID: "add-transaction",
		Method:      http.MethodPut,
		Path:        transactionPath,
		Summary:     "Raise or lower a snapshot item's balance on a day, and with another item both as one change",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *transactionInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "add-transaction", input, func(ctx context.Context) error {
			return saldaProblem(salda.AddTransaction(ctx, domain.Transaction{
				ID: input.TransactionID, ItemID: input.ItemID, Day: input.Body.Day,
				AmountGrosz: input.Body.AmountGrosz, Description: input.Body.Description,
				Pair: domain.Pair{ItemID: input.Body.OtherItemID},
			}))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "edit-transaction",
		Method:      http.MethodPatch,
		Path:        transactionPath,
		Summary:     "Edit a transaction and the other one of its pair, keeping what is left out as it is",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *transactionEditInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "edit-transaction", input, func(ctx context.Context) error {
			return saldaProblem(salda.EditTransaction(ctx, input.ItemID, input.TransactionID, domain.TransactionEdit{
				AmountGrosz: input.Body.AmountGrosz, Day: input.Body.Day, Description: input.Body.Description,
			}))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "edit-contribution",
		Method:      http.MethodPatch,
		Path:        snapshotPath + "/{itemId}/contributions/{entryId}",
		Summary:     "Edit what a budget entry contributed to a snapshot item in a month, keeping what is left out as it is",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *contributionEditInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "edit-contribution", input, func(ctx context.Context) error {
			return saldaProblem(salda.EditContribution(ctx, input.Month, input.ItemID, input.EntryID, domain.TransactionEdit{
				AmountGrosz: input.Body.AmountGrosz, Day: input.Body.Day, Description: input.Body.Description,
			}))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "delete-transaction",
		Method:      http.MethodDelete,
		Path:        transactionPath,
		Summary:     "Delete a transaction and the other one of its pair",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *TransactionKey) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "delete-transaction", input, func(ctx context.Context) error {
			return saldaProblem(salda.DeleteTransaction(ctx, input.ItemID, input.TransactionID))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "set-amount",
		Method:      http.MethodPut,
		Path:        snapshotPath + "/{itemId}/set-amount",
		Summary:     "Set the month-end balance of a snapshot item, recording the difference as a transaction, and mark it as checked",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *setAmountInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "set-amount", input, func(ctx context.Context) error {
			return saldaProblem(salda.SetAmount(ctx, input.Month, input.Body.BalanceGrosz, domain.Transaction{
				ID: input.Body.TransactionID, ItemID: input.ItemID, Day: input.Body.Day, Description: input.Body.Description,
			}))
		})
	})
}
