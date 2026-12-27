package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// planView is what a plan yields, computed on every read. Each part of it is a
// field here, filled in by viewOf from the use case's whole view.
type planView struct {
	Plan      viewedPlan          `json:"plan"`
	Groceries computedGroceryList `json:"groceries"`
	Summary   planSummary         `json:"summary"`
	Warnings  []planWarning       `json:"warnings" nullable:"false"`
	Guide     prepGuide           `json:"guide"`
}

type prepGuide struct {
	Recipes []guideRecipe `json:"recipes" nullable:"false"`
}

type guideRecipe struct {
	Number         int             `json:"number"`
	RecipeID       domain.RecipeID `json:"recipeId"`
	Name           string          `json:"name"`
	Placed         bool            `json:"placed"`
	TotalServings  float64         `json:"totalServings"`
	RecipeServings float64         `json:"recipeServings"`
	Leftovers      bool            `json:"leftovers"`
	Ingredients    []ingredient    `json:"ingredients" nullable:"false"`
	Description    string          `json:"description"`
}

// viewedPlan says which plan a view is of.
type viewedPlan struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Current   bool      `json:"current"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type planSummary struct {
	Days          []daySummary `json:"days" nullable:"false"`
	AveragePerDay macros       `json:"averagePerDay"`
}

type daySummary struct {
	ID     int64         `json:"id" doc:"The plan day's ID, as in the plan"`
	Label  string        `json:"label"`
	Macros macros        `json:"macros"`
	Meals  []mealSummary `json:"meals" nullable:"false"`
}

type mealSummary struct {
	ID          int64            `json:"id" doc:"The meal's ID, as in the plan"`
	MealType    string           `json:"mealType"`
	RecipeID    *domain.RecipeID `json:"recipeId" nullable:"true"`
	Name        string           `json:"name"`
	Placeholder bool             `json:"placeholder"`
	Servings    float64          `json:"servings"`
	Macros      nullableMacros   `json:"macros" doc:"Scaled to the servings; zero for a placeholder, null when the recipe's macros are unknown"`
}

// planWarning is something worth knowing about a plan. It never blocks anything.
type planWarning struct {
	Code     string          `json:"code" enum:"placeholder_meal,unknown_macros,leftovers,unit_case_clash"`
	Message  string          `json:"message"`
	Location warningLocation `json:"location"`
}

// warningLocation says where a warning applies. Day and meal index the plan
// document, and ingredient the recipe's ingredients. Parts that don't apply are
// left out.
type warningLocation struct {
	RecipeID   *domain.RecipeID `json:"recipeId,omitempty" nullable:"false"`
	Day        *int             `json:"day,omitempty" nullable:"false"`
	Meal       *int             `json:"meal,omitempty" nullable:"false"`
	Ingredient *int             `json:"ingredient,omitempty" nullable:"false"`
}

type planViewOutput struct {
	Body planView
}

type currentPlanView struct {
	View *planView `json:"view"`
}

// TransformSchema expresses the nullable object using JSON Schema's anyOf.
// huma's nullable tag supports scalars only.
func (currentPlanView) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Properties["view"] = &huma.Schema{AnyOf: []*huma.Schema{schema.Properties["view"], {Type: "null"}}}
	return schema
}

type currentPlanViewOutput struct{ Body currentPlanView }

func registerPlanView(api huma.API, plans *app.Plans) {
	huma.Register(api, huma.Operation{
		OperationID: "get-current-plan-view", Method: http.MethodGet,
		Path: "/current-plan/view", Summary: "Read what the current plan yields", Tags: []string{tag},
	}, func(ctx context.Context, _ *struct{}) (*currentPlanViewOutput, error) {
		view, err := plans.CurrentView(ctx)
		if err != nil {
			return nil, err
		}
		body := currentPlanView{}
		if view != nil {
			mapped := viewOf(view)
			body.View = &mapped
		}
		return &currentPlanViewOutput{Body: body}, nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "get-plan-view",
		Method:      http.MethodGet,
		Path:        "/plans/{id}/view",
		Summary:     "Read what a plan yields",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *planPath) (*planViewOutput, error) {
		view, err := plans.View(ctx, input.ID)
		if err != nil {
			return nil, planError(err)
		}
		return &planViewOutput{Body: viewOf(&view)}, nil
	})
}

func viewOf(view *app.PlanView) planView {
	return planView{
		Plan: viewedPlan{
			ID:        view.Plan.ID,
			Name:      view.Plan.Name,
			Current:   view.Plan.Current,
			UpdatedAt: view.Plan.UpdatedAt,
		},
		Groceries: groceriesOf(view.Groceries),
		Summary:   summaryOf(&view.Summary),
		Warnings:  warningsOf(view.Warnings),
		Guide:     guideOf(view.Guide),
	}
}

func warningsOf(warnings []domain.Warning) []planWarning {
	listed := make([]planWarning, 0, len(warnings))
	for _, warning := range warnings {
		listed = append(listed, planWarning{
			Code:    string(warning.Code),
			Message: warning.Message,
			Location: warningLocation{
				RecipeID:   pointerTo(warning.Location.RecipeID),
				Day:        pointerTo(warning.Location.Day),
				Meal:       pointerTo(warning.Location.Meal),
				Ingredient: pointerTo(warning.Location.Ingredient),
			},
		})
	}
	return listed
}

// pointerTo gives an unset value as nil, so that it is left out of the body while
// day 0 stays in.
func pointerTo[T any](optional domain.Optional[T]) *T {
	value, set := optional.Get()
	if !set {
		return nil
	}
	return &value
}

func summaryOf(summary *domain.Summary) planSummary {
	days := make([]daySummary, 0, len(summary.Days))
	for _, day := range summary.Days {
		meals := make([]mealSummary, 0, len(day.Meals))
		for _, meal := range day.Meals {
			meals = append(meals, mealSummary{
				ID:          meal.ID,
				MealType:    meal.MealType,
				RecipeID:    meal.RecipeID,
				Name:        meal.Name,
				Placeholder: meal.RecipeID == nil,
				Servings:    meal.Servings,
				Macros:      toOptionalMacros(meal.Macros, !meal.MacrosUnknown),
			})
		}
		days = append(days, daySummary{ID: day.ID, Label: day.Label, Macros: toMacros(day.Macros), Meals: meals})
	}
	return planSummary{Days: days, AveragePerDay: toMacros(summary.AveragePerDay)}
}

func guideOf(guide domain.PrepGuide) prepGuide {
	recipes := make([]guideRecipe, 0, len(guide.Recipes))
	for index, recipe := range guide.Recipes {
		ingredients := make([]ingredient, 0, len(recipe.Ingredients))
		for _, row := range recipe.Ingredients {
			ingredients = append(ingredients, ingredient{Amount: row.Amount, Unit: row.Unit, Name: row.Name})
		}
		recipes = append(recipes, guideRecipe{
			Number: index + 1, RecipeID: recipe.RecipeID, Name: recipe.Name, Placed: recipe.Placed,
			TotalServings: recipe.TotalServings, RecipeServings: recipe.ServingCount,
			Leftovers: recipe.Leftovers, Ingredients: ingredients, Description: recipe.Description,
		})
	}
	return prepGuide{Recipes: recipes}
}

type computedGroceryList struct {
	Items []computedGroceryItem `json:"items" nullable:"false"`
}
type computedGroceryItem struct {
	Name    string        `json:"name"`
	Amount  float64       `json:"amount"`
	Unit    string        `json:"unit,omitempty"`
	Recipes []recipeShare `json:"recipes" nullable:"false"`
}
type recipeShare struct {
	RecipeID   domain.RecipeID `json:"recipeId"`
	RecipeName string          `json:"recipeName"`
	Amount     float64         `json:"amount"`
	Unit       string          `json:"unit,omitempty"`
}

func groceriesOf(list domain.GroceryList) computedGroceryList {
	items := make([]computedGroceryItem, 0, len(list.Items))
	for _, item := range list.Items {
		shares := make([]recipeShare, 0, len(item.Recipes))
		for _, share := range item.Recipes {
			shares = append(shares, recipeShare(share))
		}
		items = append(items, computedGroceryItem{Name: item.Name, Amount: item.Amount, Unit: item.Unit, Recipes: shares})
	}
	return computedGroceryList{Items: items}

}
