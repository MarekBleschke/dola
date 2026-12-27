package api

import (
	"context"
	"net/http"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/danielgtaylor/huma/v2"
)

// GroceryAddKey makes an add by ID safe to repeat. As for a device's plan add,
// it is required, so that no add can be made twice by accident.
type GroceryAddKey struct {
	Key string `json:"key" minLength:"1" maxLength:"64" doc:"Made by the client for one add. Makes the add safe to repeat: with a key already applied to this grocery list, nothing is added and no check changes."`
}

func registerGroceryAddByID(api huma.API, lists *app.GroceryLists) {
	huma.Register(api, huma.Operation{
		OperationID: "add-plan-to-grocery-list", Method: http.MethodPost, Path: "/grocery-lists/{id}/plans",
		Summary:     "Add a plan's grocery items, with their recipe shares, to the bottom of a list",
		Description: "The items are copies of what the plan takes to buy now, as when a list is created from it. Adding the plan again adds its amounts again.",
		Tags:        []string{tag}, Errors: []int{404, 422},
	}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body struct {
			PlanID int64 `json:"planId"`
			GroceryAddKey
		}
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		list, err := lists.AddPlan(ctx, id, in.Body.PlanID, in.Body.Key)
		return &savedListOutput{list}, groceryListError(err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "add-recipe-to-grocery-list", Method: http.MethodPost, Path: "/grocery-lists/{id}/recipes",
		Summary:     "Add a recipe's grocery items, scaled to some servings, to the bottom of a list",
		Description: "The items are copies of what the recipe takes to buy now. Adding the recipe again adds its amounts again.",
		Tags:        []string{tag}, Errors: []int{404, 422},
	}, func(ctx context.Context, in *struct {
		GroceryListRef
		Body struct {
			RecipeID int64   `json:"recipeId"`
			Servings float64 `json:"servings" doc:"Above 0; fractions allowed"`
			GroceryAddKey
		}
	}) (*savedListOutput, error) {
		id, err := in.listID(ctx, lists)
		if err != nil {
			return nil, err
		}
		list, err := lists.AddRecipe(ctx, id, domain.RecipeID(in.Body.RecipeID), in.Body.Servings, in.Body.Key)
		return &savedListOutput{list}, groceryListError(err)
	})
}
