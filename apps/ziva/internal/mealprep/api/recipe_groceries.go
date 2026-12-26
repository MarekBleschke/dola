package api

import (
	"context"
	"net/http"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2"
)

type recipeGroceryItem struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit,omitempty"`
}

type recipeGroceries struct {
	ID       int64               `json:"id"`
	Name     string              `json:"name"`
	Servings float64             `json:"servings" doc:"The recipe's serving count, which the items are for"`
	Tags     []string            `json:"tags" nullable:"false"`
	Items    []recipeGroceryItem `json:"items" nullable:"false"`
}

func registerRecipeGroceries(api huma.API, recipes *app.Recipes) {
	huma.Register(api, huma.Operation{OperationID: "list-recipe-groceries", Method: http.MethodGet, Path: "/recipe-groceries", Summary: "List every recipe's grocery items, sorted by recipe name", Tags: []string{tag}}, func(ctx context.Context, _ *struct{}) (*struct {
		Body []recipeGroceries `nullable:"false"`
	}, error) {
		all, err := recipes.AllGroceries(ctx)
		if err != nil {
			return nil, err
		}
		out := &struct {
			Body []recipeGroceries `nullable:"false"`
		}{Body: make([]recipeGroceries, 0, len(all))}
		for _, r := range all {
			items := make([]recipeGroceryItem, 0, len(r.Items))
			for _, item := range r.Items {
				items = append(items, recipeGroceryItem{Name: item.Name, Amount: item.Amount, Unit: item.Unit})
			}
			out.Body = append(out.Body, recipeGroceries{ID: int64(r.ID), Name: r.Name, Servings: r.Servings, Tags: r.Tags, Items: items})
		}
		return out, nil
	})
}
