package api

import (
	"context"
	"math"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

type intakeRecipeEntry struct {
	RecipeID   int64         `json:"recipeId,omitempty" doc:"The recipe it was copied from, for reference only: the entry never changes with it"`
	PerServing *intakeMacros `json:"perServing,omitempty" doc:"The recipe's macros per serving as copied; left out when they were unknown"`
	Servings   float64       `json:"servings"`
}

type intakeRecipe struct {
	ID           int64               `json:"id"`
	Name         string              `json:"name"`
	Macros       *intakeMacros       `json:"macros,omitempty" doc:"The recipe's macros per serving as they are now; left out when unknown"`
	VariantGroup *intakeVariantGroup `json:"variantGroup,omitempty" doc:"The variant group the recipe belongs to, for grouping search results; left out when it stands alone. Entries never copy it"`
	OwnName      bool                `json:"ownName" doc:"Whether the recipe's own name matched the query, not only its variant group's; false for an empty query"`
}

type intakeVariantGroup struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type intakeRecipes struct {
	Recipes []intakeRecipe `json:"recipes" nullable:"false" doc:"In name order"`
}

// RecipeServings is how many servings of a recipe were eaten, as submitted.
type RecipeServings struct {
	Servings *float64 `json:"servings,omitempty" doc:"Above 0; fractions allowed"`
}

func (s RecipeServings) servings() float64 {
	// Missing servings can't be counted, so they're refused like a wrong number.
	if s.Servings == nil {
		return math.NaN()
	}
	return *s.Servings
}

type newRecipeEntry struct {
	MealTypeID int64 `json:"mealTypeId,omitempty"`
	RecipeID   int64 `json:"recipeId,omitempty" doc:"The recipe to copy into the entry"`
	RecipeServings
}

func registerRecipeEntries(api huma.API, days *app.Days) {
	huma.Register(api, huma.Operation{
		OperationID: "find-intake-recipes", Method: http.MethodGet, Path: "/intake-recipes",
		Summary: "Find recipes by their own or their variant group's name to add to an intake day, with their macros per serving", Tags: []string{tag},
	}, func(ctx context.Context, input *struct {
		Query string `query:"q" doc:"Every word starts a word of the recipe's name or of its variant group's name, ignoring case and diacritics; empty finds every recipe"`
	}) (*struct{ Body intakeRecipes }, error) {
		recipes, err := days.FindRecipes(ctx, input.Query)
		if err != nil {
			return nil, err
		}
		out := intakeRecipes{Recipes: make([]intakeRecipe, 0, len(recipes))}
		for _, recipe := range recipes {
			found := intakeRecipe{ID: int64(recipe.ID), Name: recipe.Name, OwnName: recipe.OwnName}
			if group := recipe.VariantGroup; group != nil {
				found.VariantGroup = &intakeVariantGroup{ID: group.ID, Name: group.Name}
			}
			if recipe.Macros != nil {
				macros := toMacros(*recipe.Macros)
				found.Macros = &macros
			}
			out.Recipes = append(out.Recipes, found)
		}
		return &struct{ Body intakeRecipes }{Body: out}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "add-intake-recipe-entry", Method: http.MethodPost, Path: "/intake-days/{date}/recipe-entries",
		Summary: "Add a recipe entry, copying the recipe's name and macros per serving, to a meal type of an intake day", Tags: []string{tag},
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Date string `path:"date" doc:"A calendar date, YYYY-MM-DD"`
		Body newRecipeEntry
	}) (*dayOutput, error) {
		body := input.Body
		return dayResult(days.AddRecipeEntry(ctx, input.Key(), input.Date, domain.MealTypeID(body.MealTypeID), domain.RecipeID(body.RecipeID), body.servings()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "change-intake-recipe-servings", Method: http.MethodPut, Path: "/intake-days/{date}/recipe-entries/{id}",
		Summary: "Change a recipe entry's servings, counted from its copy of the recipe's macros", Tags: []string{tag},
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Date string `path:"date" doc:"The entry's calendar date, YYYY-MM-DD"`
		ID   int64  `path:"id"`
		Body RecipeServings
	}) (*dayOutput, error) {
		return dayResult(days.ChangeRecipeServings(ctx, input.Date, domain.EntryID(input.ID), input.Body.servings()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "type-intake-recipe-entry-by-hand", Method: http.MethodPost, Path: "/intake-days/{date}/recipe-entries/{id}/calorie-entry",
		Summary: "Turn a recipe entry with unknown macros into a calorie entry typed by hand, in the same place", Tags: []string{tag},
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Date string `path:"date" doc:"The entry's calendar date, YYYY-MM-DD"`
		ID   int64  `path:"id"`
		Body CalorieEntryDraft
	}) (*dayOutput, error) {
		return dayResult(days.TypeRecipeEntryByHand(ctx, input.Date, domain.EntryID(input.ID), input.Body.toDomain()))
	})
}
