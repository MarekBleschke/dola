package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

type portion struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount" doc:"In the food's basis unit"`
}

type food struct {
	ID          int64     `json:"id"`
	Revision    int64     `json:"revision" doc:"Goes up with each save; a save names the one it was edited from"`
	Name        string    `json:"name"`
	Basis       string    `json:"basis" enum:"g,ml" doc:"Macros are per 100 g or per 100 ml"`
	FromCatalog bool      `json:"fromCatalog,omitempty" doc:"True when the food was copied from a Catalog product; left out otherwise"`
	Macros      macros    `json:"macros" doc:"Per 100 of the basis unit"`
	Barcode     string    `json:"barcode,omitempty" doc:"GTIN-14; left out when the food has none"`
	Portions    []portion `json:"portions" nullable:"false"`
}

// portionDraft is lenient: the use case reports a missing name or amount.
type portionDraft struct {
	Name   string  `json:"name,omitempty"`
	Amount float64 `json:"amount,omitempty"`
}

// FoodDraft is a food as submitted. The use case judges it and reports all its
// problems at once. It's exported because huma skips the fields of an
// unexported embedded struct.
type FoodDraft struct {
	Name     string         `json:"name,omitempty"`
	Basis    string         `json:"basis" enum:"g,ml" doc:"Macros are per 100 g or per 100 ml"`
	Macros   macros         `json:"macros" doc:"Per 100 of the basis unit"`
	Barcode  string         `json:"barcode,omitempty" doc:"Any EAN-8, EAN-13, UPC-A, UPC-E or GTIN-14; stored as GTIN-14"`
	Portions []portionDraft `json:"portions,omitempty"`
}

// foodSave is the food a PUT submits. Unlike the rest of it, the revision is
// required: without one, the save can't be told from a stale one.
type foodSave struct {
	FoodDraft
	Revision int64 `json:"revision" doc:"The revision this save was edited from"`
}

func (d FoodDraft) toDomain() domain.Food {
	portions := make([]domain.Portion, 0, len(d.Portions))
	for _, p := range d.Portions {
		portions = append(portions, domain.Portion{Name: p.Name, Amount: p.Amount})
	}
	return domain.Food{
		Name:     d.Name,
		Basis:    domain.Basis(d.Basis),
		Macros:   *fromMacros(&d.Macros),
		Barcode:  d.Barcode,
		Portions: portions,
	}
}

type foodOutput struct {
	Body food
}

type foodsOutput struct {
	Body []food
}

func toPortions(from []domain.Portion) []portion {
	portions := make([]portion, 0, len(from))
	for _, p := range from {
		portions = append(portions, portion{Name: p.Name, Amount: p.Amount})
	}
	return portions
}

func toFood(f domain.Food) food {
	return food{
		ID:          int64(f.ID),
		Revision:    f.Revision,
		Name:        f.Name,
		Basis:       string(f.Basis),
		FromCatalog: f.CatalogKey != "",
		Macros:      toMacros(f.Macros),
		Barcode:     f.Barcode,
		Portions:    toPortions(f.Portions),
	}
}

// foodResult maps what a use case returned onto the API's answer.
func foodResult(f domain.Food, err error) (*foodOutput, error) {
	if err != nil {
		return nil, foodProblem(err)
	}
	return &foodOutput{Body: toFood(f)}, nil
}

func foodProblem(err error) error {
	if problem := requestkeyapi.Problem(err); problem != nil {
		return problem
	}
	var invalid *app.InvalidFoodError
	switch {
	case errors.As(err, &invalid):
		details := make([]error, 0, len(invalid.Problems))
		for _, problem := range invalid.Problems {
			details = append(details, &huma.ErrorDetail{Location: problem.Location, Message: problem.Message})
		}
		return huma.Error422UnprocessableEntity("The food can't be saved.", details...)
	case errors.Is(err, app.ErrFoodNotFound):
		return huma.Error404NotFound("There is no such food.")
	case errors.Is(err, app.ErrStaleFood):
		return huma.Error409Conflict("This food changed elsewhere.")
	default:
		return err
	}
}

// RegisterFoods adds the operations on the user's own foods, and on searching
// them together with the Catalog, under meal prep's tag.
func RegisterFoods(api huma.API, foods *app.Foods) {
	registerFoodSearch(api, foods)
	huma.Register(api, huma.Operation{
		OperationID: "list-foods", Method: http.MethodGet, Path: "/foods",
		Summary: "List or search the user's foods, sorted by name", Tags: []string{tag},
	}, func(ctx context.Context, input *struct {
		Query string `query:"q" doc:"Every word must start a word of the name, ignoring case and diacritics. Left out, every food is listed."`
	}) (*foodsOutput, error) {
		found, err := foods.Search(ctx, input.Query)
		if err != nil {
			return nil, err
		}
		body := make([]food, 0, len(found))
		for _, f := range found {
			body = append(body, toFood(f))
		}
		return &foodsOutput{Body: body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "create-food", Method: http.MethodPost, Path: "/foods",
		Summary: "Create a food by hand", Tags: []string{tag},
		DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusGone, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		requestkeyapi.Input
		Body FoodDraft
	}) (*foodOutput, error) {
		return foodResult(foods.Create(ctx, input.Key(), input.Body.toDomain()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-food", Method: http.MethodGet, Path: "/foods/{id}",
		Summary: "Read a food", Tags: []string{tag}, Errors: []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID int64 `path:"id"`
	}) (*foodOutput, error) {
		return foodResult(foods.Get(ctx, domain.FoodID(input.ID)))
	})

	huma.Register(api, huma.Operation{
		OperationID: "save-food", Method: http.MethodPut, Path: "/foods/{id}",
		Summary: "Replace a whole food, its portions included", Tags: []string{tag},
		Errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		ID   int64 `path:"id"`
		Body foodSave
	}) (*foodOutput, error) {
		return foodResult(foods.Update(ctx, domain.FoodID(input.ID), input.Body.Revision, input.Body.toDomain()))
	})

	huma.Register(api, huma.Operation{
		OperationID: "delete-food", Method: http.MethodDelete, Path: "/foods/{id}",
		Summary:     "Delete a food, or with dryRun say what deleting it would change",
		Description: "Ingredients linked to the food keep their names, unlinked, so their recipes' computed macros change.",
		Tags:        []string{tag}, Errors: []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID     int64 `path:"id"`
		DryRun bool  `query:"dryRun" doc:"Only count the recipes, deleting nothing"`
	}) (*foodDeletionOutput, error) {
		id := domain.FoodID(input.ID)
		var recipes int
		var err error
		if input.DryRun {
			recipes, err = foods.RecipesUsing(ctx, id)
		} else {
			recipes, err = foods.Delete(ctx, id)
		}
		if err != nil {
			return nil, foodProblem(err)
		}
		return &foodDeletionOutput{Body: FoodDeletion{Deleted: !input.DryRun, Recipes: recipes}}, nil
	})
}

// FoodDeletion says what deleting a food changes.
type FoodDeletion struct {
	Deleted bool `json:"deleted" doc:"False for a dry run"`
	Recipes int  `json:"recipes" doc:"How many recipes have ingredients linked to the food, which deleting it unlinks"`
}

type foodDeletionOutput struct {
	Body FoodDeletion
}
