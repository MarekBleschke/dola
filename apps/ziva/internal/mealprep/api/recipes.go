package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

type macros struct {
	Calories float64 `json:"calories"`
	Protein  float64 `json:"protein"`
	Carbs    float64 `json:"carbs"`
	Fat      float64 `json:"fat"`
}

type ingredient struct {
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit,omitempty"`
	Name   string  `json:"name"`
}

// recipeIngredient is an ingredient as its recipe shows it, with its link.
type recipeIngredient struct {
	Amount  float64     `json:"amount"`
	Unit    string      `json:"unit,omitempty"`
	Name    string      `json:"name"`
	Food    *linkedFood `json:"food,omitempty" doc:"The food a linked ingredient names; left out when it is unlinked"`
	Counted bool        `json:"counted" doc:"Whether the ingredient counts towards the computed macros"`
	Warning string      `json:"warning,omitempty" doc:"Why a linked ingredient is not counted"`
}

// linkedFood is what a recipe shows of the food an ingredient links to: enough
// for a client to count the ingredient as it is edited.
type linkedFood struct {
	ID       int64     `json:"id"`
	Name     string    `json:"name"`
	Basis    string    `json:"basis" enum:"g,ml"`
	Macros   macros    `json:"macros" doc:"Per 100 of the basis unit"`
	Portions []portion `json:"portions" nullable:"false"`
}

// computedMacros is what a recipe's counted ingredients add up to.
type computedMacros struct {
	Macros  nullableMacros `json:"macros" doc:"Per serving; null when no ingredient is counted"`
	Counted int            `json:"counted" doc:"How many ingredients are counted"`
	Total   int            `json:"total" doc:"How many ingredients the recipe has"`
}

type recipeUse struct {
	PlanID    int64  `json:"planId"`
	PlanName  string `json:"planName"`
	MealCount int    `json:"mealCount"`
}

type recipeDocument struct {
	ID            int64                `json:"id"`
	Revision      int64                `json:"revision"`
	Name          string               `json:"name"`
	Servings      float64              `json:"servings"`
	Tags          []string             `json:"tags" nullable:"false"`
	MacroOverride nullableMacros       `json:"macroOverride" doc:"The macro override per serving, typed by hand; null when there is none"`
	Macros        nullableMacros       `json:"macros" doc:"The recipe's macros per serving: its override, otherwise its computed macros; null when they are unknown"`
	Computed      computedMacros       `json:"computed" doc:"The macros computed from the recipe's linked ingredients, beside any override"`
	Ingredients   []recipeIngredient   `json:"ingredients" nullable:"false"`
	Description   string               `json:"description"`
	UsedBy        []recipeUse          `json:"usedBy" nullable:"false"`
	VariantGroup  nullableVariantGroup `json:"variantGroup" doc:"The variant group the recipe belongs to; null when it stands alone"`
}

type recipeSummary struct {
	ID              int64                `json:"id"`
	Name            string               `json:"name"`
	Servings        float64              `json:"servings"`
	Tags            []string             `json:"tags" nullable:"false"`
	Macros          nullableMacros       `json:"macros" doc:"Per serving; null when they are unknown"`
	IngredientCount int                  `json:"ingredientCount"`
	UsedByPlanCount int                  `json:"usedByPlanCount"`
	VariantGroup    nullableVariantGroup `json:"variantGroup" doc:"The variant group the recipe belongs to; null when it stands alone"`
}

type recipesOutput struct {
	Body []recipeSummary
}

// ingredientDraft is lenient like RecipeDraft: a missing amount or name is
// reported by the use case, alongside every other problem.
type ingredientDraft struct {
	Amount float64 `json:"amount,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	Name   string  `json:"name,omitempty"`
	FoodID *int64  `json:"foodId,omitempty" doc:"The food to link the ingredient to; left out to leave it unlinked"`
	// CatalogKey is a string rather than a pointer, as no key is empty.
	CatalogKey string   `json:"catalogKey,omitempty" doc:"A Catalog product to link the ingredient to, in place of foodId. Saving copies it into a food, or reuses the food copied from it before"`
	NewFood    *NewFood `json:"newFood,omitempty" doc:"A food to create and link the ingredient to, in place of foodId or catalogKey, such as a custom ingredient's. Saving always creates it, even when a food has its name"`
	Uncounted  bool     `json:"uncounted,omitempty" doc:"Don't count: keep the ingredient unlinked, in place of foodId, catalogKey or newFood. Without it, saving links a new unlinked ingredient to the food its name was last linked to"`
}

// NewFood is a food described where it is used. Like FoodDraft, it is lenient:
// the use case reports its problems. It's exported for its schema name.
type NewFood struct {
	Name    string        `json:"name,omitempty"`
	Basis   string        `json:"basis" enum:"g,ml" doc:"Macros are per 100 g or per 100 ml"`
	Macros  macros        `json:"macros" doc:"Per 100 of the basis unit"`
	Portion *portionDraft `json:"portion,omitempty" doc:"A named measure in the basis unit, such as the grams in one of the ingredient's unit"`
}

func (n *NewFood) toApp() *app.NewFood {
	if n == nil {
		return nil
	}
	food := &app.NewFood{Name: n.Name, Basis: domain.Basis(n.Basis), Macros: *fromMacros(&n.Macros)}
	if n.Portion != nil {
		food.Portion = &domain.Portion{Name: n.Portion.Name, Amount: n.Portion.Amount}
	}
	return food
}

// RecipeDraft is the submitted document. Everything in it is optional, because
// the use case judges it and reports all its problems at once. It's exported
// because huma skips the fields of an unexported embedded struct.
type RecipeDraft struct {
	Name     string   `json:"name,omitempty"`
	Servings *float64 `json:"servings,omitempty" doc:"Defaults to 1"`
	Tags     []string `json:"tags,omitempty"`
	// MacroOverride is all four values or none, so each value is required.
	MacroOverride  *macros           `json:"macroOverride,omitempty" doc:"The macro override per serving: all four values, or left out for none"`
	Ingredients    []ingredientDraft `json:"ingredients,omitempty"`
	Description    string            `json:"description,omitempty"`
	VariantGroupID *int64            `json:"variantGroupId,omitempty" nullable:"true" doc:"The variant group the recipe belongs to: another group moves it there, and null or leaving it out makes it stand alone"`
}

func (d RecipeDraft) toApp() app.RecipeDraft {
	ingredients := make([]app.IngredientDraft, 0, len(d.Ingredients))
	for _, i := range d.Ingredients {
		ingredient := app.IngredientDraft{
			Amount: i.Amount, Unit: i.Unit, Name: i.Name,
			Food:      app.FoodReference{CatalogKey: i.CatalogKey, New: i.NewFood.toApp()},
			Uncounted: i.Uncounted,
		}
		if i.FoodID != nil {
			ingredient.Food.ID = domain.FoodID(*i.FoodID)
		}
		ingredients = append(ingredients, ingredient)
	}
	var group *domain.VariantGroupID
	if d.VariantGroupID != nil {
		id := domain.VariantGroupID(*d.VariantGroupID)
		group = &id
	}
	return app.RecipeDraft{
		VariantGroup:  group,
		Name:          d.Name,
		Servings:      d.Servings,
		Tags:          d.Tags,
		MacroOverride: fromMacros(d.MacroOverride),
		Ingredients:   ingredients,
		Description:   d.Description,
	}
}

// recipeSave is the document a PUT submits. Unlike the rest of it, the revision
// is required: without one, the save can't be told from a stale one.
type recipeSave struct {
	RecipeDraft
	Revision int64 `json:"revision" doc:"The revision this save was edited from"`
}

type recipeOutput struct {
	Body recipeDocument
}

func toMacros(m domain.Macros) macros {
	return macros{Calories: m.Calories, Protein: m.Protein, Carbs: m.Carbs, Fat: m.Fat}
}

// nullableMacros is macros or null. Huma can't mark a struct field nullable, so
// the type gives its own schema: the Macros schema, or null.
type nullableMacros struct {
	value *macros
}

func (n nullableMacros) MarshalJSON() ([]byte, error) {
	return json.Marshal(n.value)
}

func (nullableMacros) Schema(r huma.Registry) *huma.Schema {
	return &huma.Schema{OneOf: []*huma.Schema{
		r.Schema(reflect.TypeFor[macros](), true, ""),
		{Type: huma.TypeNull},
	}}
}

// toOptionalMacros returns null for macros that aren't known.
func toOptionalMacros(m domain.Macros, known bool) nullableMacros {
	if !known {
		return nullableMacros{}
	}
	result := toMacros(m)
	return nullableMacros{value: &result}
}

func fromMacros(m *macros) *domain.Macros {
	if m == nil {
		return nil
	}
	return &domain.Macros{Calories: m.Calories, Protein: m.Protein, Carbs: m.Carbs, Fat: m.Fat}
}

func toRecipeOutput(document app.RecipeDocument) *recipeOutput {
	computed := document.Computed()
	warnings := make(map[string]string, len(computed.Warnings))
	for _, warning := range computed.Warnings {
		warnings[warning.Location] = warning.Message
	}
	ingredients := make([]recipeIngredient, 0, len(document.Ingredients))
	for index, i := range document.Ingredients {
		row := recipeIngredient{Amount: i.Amount, Unit: i.Unit, Name: i.Name}
		if i.Food != nil {
			row.Food = &linkedFood{
				ID:       int64(i.Food.ID),
				Name:     i.Food.Name,
				Basis:    string(i.Food.Basis),
				Macros:   toMacros(i.Food.Macros),
				Portions: toPortions(i.Food.Portions),
			}
			row.Warning = warnings[fmt.Sprintf("ingredients[%d]", index)]
			row.Counted = row.Warning == ""
		}
		ingredients = append(ingredients, row)
	}
	usedBy := make([]recipeUse, 0, len(document.UsedBy))
	for _, u := range document.UsedBy {
		usedBy = append(usedBy, recipeUse{PlanID: u.PlanID, PlanName: u.PlanName, MealCount: u.MealCount})
	}
	return &recipeOutput{Body: recipeDocument{
		ID:            int64(document.ID),
		Revision:      document.Revision,
		Name:          document.Name,
		Servings:      document.Servings,
		Tags:          document.Tags,
		MacroOverride: overrideOf(document.MacroOverride),
		Macros:        toOptionalMacros(document.Macros()),
		Computed: computedMacros{
			Macros:  toOptionalMacros(computed.Macros, computed.Known()),
			Counted: computed.Counted,
			Total:   computed.Total,
		},
		Ingredients:  ingredients,
		Description:  document.Description,
		UsedBy:       usedBy,
		VariantGroup: variantGroupOf(document.VariantGroup),
	}}
}

func overrideOf(m *domain.Macros) nullableMacros {
	if m == nil {
		return nullableMacros{}
	}
	return toOptionalMacros(*m, true)
}

// recipeResult maps what a use case returned onto the API's answer.
func recipeResult(document app.RecipeDocument, err error) (*recipeOutput, error) {
	if refused := requestkeyapi.Problem(err); refused != nil {
		return nil, refused
	}
	var invalid *app.InvalidRecipeError
	switch {
	case err == nil:
		return toRecipeOutput(document), nil
	case errors.As(err, &invalid):
		details := make([]error, 0, len(invalid.Problems))
		for _, problem := range invalid.Problems {
			details = append(details, &huma.ErrorDetail{Location: problem.Location, Message: problem.Message})
		}
		return nil, huma.Error422UnprocessableEntity("The recipe can't be saved.", details...)
	case errors.Is(err, app.ErrRecipeNotFound):
		return nil, huma.Error404NotFound("There is no such recipe.")
	case errors.Is(err, app.ErrStaleRecipe):
		return nil, huma.Error409Conflict("This recipe changed elsewhere.")
	default:
		return nil, err
	}
}

func registerRecipes(api huma.API, recipes *app.Recipes) {
	registerRecipeGroceries(api, recipes)
	huma.Register(api, huma.Operation{
		OperationID: "delete-recipe", Method: http.MethodDelete, Path: "/recipes/{id}",
		Summary: "Delete a recipe, preserving its meals as placeholders", Tags: []string{tag},
		DefaultStatus: http.StatusNoContent, Errors: []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID int64 `path:"id"`
	}) (*struct{}, error) {
		err := recipes.Delete(ctx, domain.RecipeID(input.ID))
		if errors.Is(err, app.ErrRecipeNotFound) {
			return nil, huma.Error404NotFound("There is no such recipe.")
		}
		return nil, err
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-recipes",
		Method:      http.MethodGet,
		Path:        "/recipes",
		Summary:     "List the recipe library, sorted by name",
		Tags:        []string{tag},
	}, func(ctx context.Context, input *struct {
		Query string `query:"q" doc:"Only recipes whose own name or variant group's name has a word starting with each word of this, in any order, ignoring case and diacritics; left out or blank for every recipe"`
	}) (*recipesOutput, error) {
		list, err := recipes.Search(ctx, input.Query)
		if err != nil {
			return nil, err
		}
		body := make([]recipeSummary, 0, len(list))
		for _, r := range list {
			body = append(body, recipeSummary{
				ID:              int64(r.ID),
				Name:            r.Name,
				Servings:        r.Servings,
				Tags:            r.Tags,
				Macros:          toOptionalMacros(r.Macros()),
				IngredientCount: r.IngredientCount,
				UsedByPlanCount: r.UsedByPlanCount,
				VariantGroup:    variantGroupOf(r.VariantGroup),
			})
		}
		return &recipesOutput{Body: body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-recipe",
		Method:        http.MethodPost,
		Path:          "/recipes",
		Summary:       "Create a recipe",
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Body RecipeDraft
	}) (*recipeOutput, error) {
		return recipeResult(recipes.Create(ctx, input.Key(), input.Body.toApp()))
	})

	huma.Register(api, huma.Operation{
		OperationID:   "duplicate-recipe-as-variant",
		Method:        http.MethodPost,
		Path:          "/recipes/{id}/duplicate-as-variant",
		Summary:       "Copy a recipe in a variant group into a new variant under a new name",
		Description:   "The copy has the original's ingredients with their food links, servings, description, tags and macro override, and joins its group. A recipe in no group answers 409.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusNotFound, http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		ID   int64 `path:"id"`
		Body struct {
			Name string `json:"name"`
		}
	}) (*recipeOutput, error) {
		document, err := recipes.DuplicateAsVariant(ctx, input.Key(), domain.RecipeID(input.ID), input.Body.Name)
		if errors.Is(err, app.ErrRecipeNotInVariantGroup) {
			return nil, huma.Error409Conflict("This recipe is not in a variant group.")
		}
		return recipeResult(document, err)
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-recipe",
		Method:      http.MethodGet,
		Path:        "/recipes/{id}",
		Summary:     "Read a whole recipe",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID int64 `path:"id"`
	}) (*recipeOutput, error) {
		return recipeResult(recipes.Get(ctx, domain.RecipeID(input.ID)))
	})

	huma.Register(api, huma.Operation{
		OperationID: "save-recipe",
		Method:      http.MethodPut,
		Path:        "/recipes/{id}",
		Summary:     "Replace a whole recipe",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		ID   int64 `path:"id"`
		Body recipeSave
	}) (*recipeOutput, error) {
		return recipeResult(recipes.Update(ctx, domain.RecipeID(input.ID), input.Body.Revision, input.Body.toApp()))
	})

	registerVariantGroupMembers(api, recipes)
}
