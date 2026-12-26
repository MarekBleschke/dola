package api

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/app"
	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

const itemPath = "/snapshot-items/{itemId}"

type createSnapshotItemInput struct {
	SnapshotItemID
	saves.Key
	Body struct {
		Name         string   `json:"name" minLength:"1" maxLength:"100"`
		Kind         string   `json:"kind" enum:"account,deposit,fund,cash,asset,investment,liability"`
		ActiveFrom   string   `json:"activeFrom" pattern:"^[0-9]{4}-(0[1-9]|1[0-2])$"`
		AccountID    *string  `json:"accountId,omitempty" doc:"Containing account for a fund allocation"`
		HoldingIDs   []string `json:"holdingIds,omitempty" maxItems:"100" doc:"Accounts or term deposits backing a skarbonka"`
		TargetGrosz  *int64   `json:"targetGrosz,omitempty" minimum:"1" maximum:"999999999999" doc:"Target amount in PLN grosz, only for a skarbonka"`
		TargetMonth  *string  `json:"targetMonth,omitempty" pattern:"^[0-9]{4}-(0[1-9]|1[0-2])$" doc:"Month by whose end the target amount should be there, only for a skarbonka"`
		Note         string   `json:"note,omitempty" doc:"Up to 500 characters after trimming, only for a skarbonka"`
		BalanceGrosz int64    `json:"balanceGrosz,omitempty" minimum:"-999999999999" maximum:"999999999999" doc:"Balance in PLN grosz that the item starts with, zero when omitted. For a debt, the positive amount owed"`
	}
}

// clearable is a field of an edit that can be left out, which keeps the value, or null, which
// clears it. A pointer couldn't tell the two apart.
type clearable[T any] domain.FieldEdit[T]

func (c *clearable[T]) UnmarshalJSON(data []byte) error {
	c.IsEdited = true
	return json.Unmarshal(data, &c.Value)
}

func (clearable[T]) Schema(registry huma.Registry) *huma.Schema {
	schema := huma.SchemaFromType(registry, reflect.TypeFor[T]())
	schema.Nullable = true
	return schema
}

type targetEditInput struct {
	SnapshotItemID
	saves.Key
	Body struct {
		TargetGrosz clearable[int64]  `json:"targetGrosz,omitzero" minimum:"1" maximum:"999999999999" doc:"Target amount in PLN grosz, or null to clear it"`
		TargetMonth clearable[string] `json:"targetMonth,omitzero" pattern:"^[0-9]{4}-(0[1-9]|1[0-2])$" doc:"Month by whose end the target amount should be there, or null to clear it"`
		Note        *string           `json:"note,omitempty" doc:"Up to 500 characters after trimming, or empty to clear it"`
	}
}

type retireSnapshotItemInput struct {
	SnapshotItemID
	saves.Key
	Body struct {
		RetiredFrom string `json:"retiredFrom" pattern:"^[0-9]{4}-(0[1-9]|1[0-2])$" doc:"First calendar month in which the item is inactive"`
	}
}

type renameSnapshotItemInput struct {
	saves.Key
	ItemID string `path:"itemId" minLength:"1" maxLength:"100"`
	Body   renameBody
}

type snapshotOrderInput struct {
	saves.Key
	Body struct {
		ItemIDs []string `json:"itemIds" minItems:"1" maxItems:"500" doc:"Snapshot items in their new order; items not listed keep their place"`
	}
}

// retirementBlocker is one record that still needs an item from the retirement month on.
type retirementBlocker struct {
	Kind  string `json:"kind"`
	Name  string `json:"name,omitempty"`
	Month string `json:"month" doc:"First month in which the record needs the item, the latest finished one, or the one that ends with a balance"`
}

func registerSnapshotItems(api huma.API, receipts *saves.Receipts, salda *app.Salda) {
	huma.Register(api, huma.Operation{
		OperationID: "add-snapshot-item",
		Method:      http.MethodPut,
		Path:        itemPath,
		Summary:     "Add a snapshot item with a client-assigned ID and its opening transaction",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *createSnapshotItemInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "add-snapshot-item", input, func(ctx context.Context) error {
			return saldaProblem(salda.Add(ctx, input.ItemID, domain.NewItem{
				Name: input.Body.Name, Kind: domain.ItemKind(input.Body.Kind), ActiveFrom: input.Body.ActiveFrom,
				AccountID: input.Body.AccountID, HoldingIDs: input.Body.HoldingIDs,
				Target:       domain.Target{AmountGrosz: input.Body.TargetGrosz, Month: input.Body.TargetMonth, Note: input.Body.Note},
				BalanceGrosz: input.Body.BalanceGrosz,
			}))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "retire-snapshot-item",
		Method:      http.MethodPut,
		Path:        itemPath + "/retirement",
		Summary:     "Retire a snapshot item from a calendar month",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *retireSnapshotItemInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "retire-snapshot-item", input, func(ctx context.Context) error {
			return saldaProblem(salda.Retire(ctx, input.ItemID, input.Body.RetiredFrom))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "rename-snapshot-item",
		Method:      http.MethodPut,
		Path:        itemPath + "/name",
		Summary:     "Rename a snapshot item in every month",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *renameSnapshotItemInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "rename-snapshot-item", input, func(ctx context.Context) error {
			return saldaProblem(salda.Rename(ctx, input.ItemID, input.Body.Name))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "edit-skarbonka-target",
		Method:      http.MethodPatch,
		Path:        itemPath + "/target",
		Summary:     "Edit a skarbonka's target amount, target month and note in every month, keeping what is left out as it is",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *targetEditInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "edit-skarbonka-target", input, func(ctx context.Context) error {
			return saldaProblem(salda.EditTarget(ctx, input.ItemID, domain.TargetEdit{
				AmountGrosz: domain.FieldEdit[int64](input.Body.TargetGrosz), Month: domain.FieldEdit[string](input.Body.TargetMonth), Note: input.Body.Note,
			}))
		})
	})
	huma.Register(api, huma.Operation{
		OperationID: "order-snapshot-items",
		Method:      http.MethodPut,
		Path:        "/snapshot-item-order",
		Summary:     "Reorder snapshot items within the places they already hold",
		Tags:        []string{tag},
		Errors:      []int{http.StatusConflict, http.StatusUnprocessableEntity, http.StatusInternalServerError},
	}, func(ctx context.Context, input *snapshotOrderInput) (*struct{}, error) {
		return nil, receipts.Once(ctx, input.SaveID, "order-snapshot-items", input, func(ctx context.Context) error {
			return saldaProblem(salda.Reorder(ctx, input.Body.ItemIDs))
		})
	})
}

// retirementBlockers returns what still needs an item as the details of a refusal.
func retirementBlockers(inUse domain.ItemInUse) []error {
	details := make([]error, 0, len(inUse.Blockers))
	for _, blocker := range inUse.Blockers {
		details = append(details, &huma.ErrorDetail{
			Message: "The item is still in use", Value: retirementBlocker{string(blocker.Kind), blocker.Name, blocker.Month},
		})
	}
	return details
}
