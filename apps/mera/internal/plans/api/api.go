// Package api is the HTTP adapter of the plans. Handlers stay thin: decode, call a use
// case, map the result. A write runs as one save, with its receipt.
package api

import (
	"errors"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

const tag = "plans"

// Register adds the operations of the plans to the shared API, under their own tag.
func Register(api huma.API, receipts *saves.Receipts, fwn *app.FWN, bills *app.Bills) {
	doc := api.OpenAPI()
	doc.Tags = append(doc.Tags, &huma.Tag{Name: tag, Description: "FWN and Opłaty"})
	registerFWN(api, receipts, fwn)
	registerBills(api, receipts, bills)
}

// problem maps a use case's error to the status the contract gives it. failure says
// what went wrong when it isn't a refusal.
func problem(err error, failure string) error {
	var invalid domain.Invalid
	var conflict domain.Conflict
	switch {
	case err == nil:
		return nil
	case errors.As(err, &invalid):
		return huma.Error422UnprocessableEntity(invalid.Error())
	case errors.As(err, &conflict):
		return huma.Error409Conflict(conflict.Error())
	default:
		// The cause is for the server's log: the response says only what went wrong.
		slog.Error(failure, "error", err)
		return huma.Error500InternalServerError(failure)
	}
}
