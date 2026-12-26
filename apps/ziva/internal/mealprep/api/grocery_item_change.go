package api

import (
	"context"
	"net/http"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2"
)

func registerGroceryItemChange(api huma.API, lists *app.GroceryLists) {
	huma.Register(api, huma.Operation{OperationID: "change-grocery-item", Method: http.MethodPost, Path: "/grocery-lists/{id}/item-changes", Summary: "Change only the given fields of a grocery item, at most once per key", Tags: []string{tag}, Errors: []int{404, 422}}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body app.GroceryItemChange
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		l, err := lists.ChangeItem(ctx, id, in.Body)
		return &savedListOutput{l}, groceryListError(err)
	})
}
