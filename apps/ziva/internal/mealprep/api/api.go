// Package api is meal prep's HTTP adapter. Handlers stay thin: decode, call a
// use case, map the result.
package api

import (
	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

const tag = "mealprep"

// Register adds meal prep's operations to the shared API, under its own tag.
func Register(api huma.API, mealTypes *app.MealTypes, recipes *app.Recipes, plans *app.Plans) {
	doc := api.OpenAPI()
	doc.Tags = append(doc.Tags, &huma.Tag{Name: tag, Description: "Meal prep"})
	registerHealth(api)
	registerMealTypes(api, mealTypes)
	registerRecipes(api, recipes)
	registerIngredients(api)
	registerPlans(api, plans)
	registerPlanChanges(api, plans)
	registerPlanView(api, plans)
}
