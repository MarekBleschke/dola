package api

import (
	"context"
	"net/http"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2"
)

func registerGroceryAddPlan(api huma.API, lists *app.GroceryLists) {
	huma.Register(api, huma.Operation{OperationID: "add-plan-items-to-grocery-list", Method: http.MethodPost, Path: "/grocery-lists/{id}/plan-items", Summary: "Add a plan as the grocery items a device showed for it, with their recipe shares", Tags: []string{tag}, Errors: []int{404, 422}}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body app.GroceryPlanItems
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		list, err := lists.AddPlanItems(ctx, id, in.Body)
		return &savedListOutput{list}, groceryListError(err)
	})
}
