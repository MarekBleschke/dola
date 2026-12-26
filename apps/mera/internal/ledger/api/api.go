// Package api is the HTTP adapter of the ledger. Handlers stay thin: decode, call a use
// case, map the result. A write that names its save runs as one, with its receipt.
package api

import (
	"errors"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

const tag = "ledger"

const monthPath = "/months/{month}"

type MonthInput struct {
	Month string `path:"month" pattern:"^[0-9]{4}-(0[1-9]|1[0-2])$" doc:"Calendar month in YYYY-MM format"`
}

// A name is a label on the item, like its order: renaming changes it in every month.
type renameBody struct {
	Name string `json:"name" minLength:"1" maxLength:"100" doc:"The new name, shown in every month"`
}

// refusal says in a conflict's details why the ledger refused a change, so that the app can
// say what to do. The month is the one it is about, such as the one to reopen first.
type refusal struct {
	Reason string `json:"reason"`
	Month  string `json:"month,omitempty"`
	// Item is the name of the other item of a pair, when it is the one that refuses.
	Item string `json:"item,omitempty"`
}

// Register adds the operations of the ledger to the shared API, under their own tag.
func Register(api huma.API, receipts *saves.Receipts, budget *app.Budget, salda *app.Salda, months *app.Months) {
	doc := api.OpenAPI()
	doc.Tags = append(doc.Tags, &huma.Tag{Name: tag, Description: "Budżet, Salda and finishing a month"})
	registerBudget(api, receipts, budget)
	registerSnapshots(api, receipts, salda)
	registerSnapshotItems(api, receipts, salda)
	registerTransactions(api, receipts, salda)
	registerMonthStatus(api, months)
}

// problem maps a use case's error to the status the contract gives it. failure says
// what went wrong when it isn't a refusal.
func problem(err error, failure string) error {
	var invalid domain.Invalid
	var conflict domain.Conflict
	var refused domain.Refused
	var inUse domain.ItemInUse
	switch {
	case err == nil:
		return nil
	case errors.As(err, &invalid):
		return huma.Error422UnprocessableEntity(invalid.Error())
	case errors.As(err, &conflict):
		return huma.Error409Conflict(conflict.Error())
	case errors.As(err, &refused):
		return huma.Error409Conflict(refused.Error(), &huma.ErrorDetail{
			Message: refused.Error(), Value: refusal{string(refused.Reason), refused.Month, refused.Item},
		})
	case errors.As(err, &inUse):
		return huma.Error409Conflict(inUse.Error(), retirementBlockers(inUse)...)
	default:
		// The cause is for the server's log: the response says only what went wrong.
		slog.Error(failure, "error", err)
		return huma.Error500InternalServerError(failure)
	}
}
