package saves

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// Key is the part of a write's input that names the save. Embed it in the input.
type Key struct {
	SaveID string `header:"Idempotency-Key" pattern:"^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$" doc:"Optional save ID reused for retries of the same change"`
}

type saveReceiptInput struct {
	SaveID string `path:"saveId" pattern:"^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$"`
}

type saveReceiptOutput struct {
	Body struct {
		Applied bool `json:"applied" doc:"Whether this save has committed"`
	}
}

// Register adds the check of a save to the API.
func Register(api huma.API, receipts *Receipts) {
	huma.Register(api, huma.Operation{
		OperationID: "check-save",
		Method:      http.MethodGet,
		Path:        "/saves/{saveId}",
		Summary:     "Check whether a save committed",
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *saveReceiptInput) (*saveReceiptOutput, error) {
		applied, err := receipts.Applied(ctx, input.SaveID)
		if err != nil {
			return nil, problem(err)
		}
		output := new(saveReceiptOutput)
		output.Body.Applied = applied
		return output, nil
	})
}

// Once runs an operation's work and stores it together with its receipt, in the one
// transaction that work's context carries. Repeating a stored change with the same ID
// succeeds without running work. The same ID with another operation or input is
// refused. Without an ID, work just runs.
//
// work returns the problem to answer with, and Once's own errors are problems too.
func (r *Receipts) Once(ctx context.Context, id, operation string, input any, work func(ctx context.Context) error) error {
	var refused error
	err := r.transactions.InTransaction(ctx, func(ctx context.Context) error {
		if id != "" {
			if repeated, err := r.record(ctx, id, operation, input); err != nil || repeated {
				return err
			}
		}
		refused = work(ctx)
		return refused
	})
	if refused != nil {
		return refused
	}
	return problem(err)
}

func problem(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrReused):
		return huma.Error409Conflict(err.Error())
	default:
		slog.Error("access save receipt", "error", err)
		return huma.Error500InternalServerError("Could not verify the save")
	}
}
