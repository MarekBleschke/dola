package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// recipeBook is a recipe book, as creating or renaming one answers.
type recipeBook struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// recipeBookSummary is a recipe book in the list of books.
type recipeBookSummary struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	RecipeCount int    `json:"recipeCount" doc:"How many distinct recipes the book contains"`
	RecipeBookContents
}

// RecipeBookContents is what is filed in a recipe book. It is exported because
// the OpenAPI schema leaves out unexported embedded structs.
type RecipeBookContents struct {
	RecipeIDs       []int64 `json:"recipeIds" nullable:"false" doc:"The recipes filed in the book one by one, variants included"`
	VariantGroupIDs []int64 `json:"variantGroupIds" nullable:"false" doc:"The variant groups filed in the book whole. It also contains the recipes they have now, which recipeIds leaves out unless they are filed on their own too"`
}

// recipeBookDocument is one recipe book with its contents.
type recipeBookDocument struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	RecipeBookContents
}

type recipeBookDocumentOutput struct {
	Body recipeBookDocument
}

type recipeBooksOutput struct {
	Body []recipeBookSummary
}

type recipeBookOutput struct {
	Body recipeBook
}

// recipeBookName is what a client sends to name a book. Blank names are left
// for the use case to reject, so that every name problem reads the same.
type recipeBookName struct {
	Name string `json:"name"`
}

func toRecipeBook(book domain.RecipeBook) recipeBook {
	return recipeBook{ID: int64(book.ID), Name: book.Name}
}

func toRecipeBookContents(recipes []domain.RecipeID, groups []domain.VariantGroupID) RecipeBookContents {
	contents := RecipeBookContents{RecipeIDs: make([]int64, 0, len(recipes)), VariantGroupIDs: make([]int64, 0, len(groups))}
	for _, recipe := range recipes {
		contents.RecipeIDs = append(contents.RecipeIDs, int64(recipe))
	}
	for _, group := range groups {
		contents.VariantGroupIDs = append(contents.VariantGroupIDs, int64(group))
	}
	return contents
}

// RegisterRecipeBooks adds the recipe book operations to the API, under meal
// prep's tag.
func RegisterRecipeBooks(api huma.API, books *app.RecipeBooks) {
	huma.Register(api, huma.Operation{
		OperationID: "list-recipe-books",
		Method:      http.MethodGet,
		Path:        "/recipe-books",
		Summary:     "List the recipe books, empty ones included, sorted by name",
		Tags:        []string{tag},
	}, func(ctx context.Context, _ *struct{}) (*recipeBooksOutput, error) {
		list, err := books.List(ctx)
		if err != nil {
			return nil, err
		}
		body := make([]recipeBookSummary, 0, len(list))
		for _, book := range list {
			body = append(body, recipeBookSummary{ID: int64(book.ID), Name: book.Name, RecipeCount: book.RecipeCount, RecipeBookContents: toRecipeBookContents(book.Recipes, book.Groups)})
		}
		return &recipeBooksOutput{Body: body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-recipe-book",
		Method:        http.MethodPost,
		Path:          "/recipe-books",
		Summary:       "Create an empty recipe book",
		Description:   "The name is trimmed and must be unique ignoring case.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Body recipeBookName
	}) (*recipeBookOutput, error) {
		created, err := books.Create(ctx, input.Body.Name)
		if err != nil {
			return nil, recipeBookProblem(err)
		}
		return &recipeBookOutput{Body: toRecipeBook(created)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "rename-recipe-book",
		Method:      http.MethodPatch,
		Path:        "/recipe-books/{id}",
		Summary:     "Rename a recipe book",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		ID   int64 `path:"id"`
		Body recipeBookName
	}) (*recipeBookOutput, error) {
		renamed, err := books.Rename(ctx, domain.RecipeBookID(input.ID), input.Body.Name)
		if err != nil {
			return nil, recipeBookProblem(err)
		}
		return &recipeBookOutput{Body: toRecipeBook(renamed)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-recipe-book",
		Method:        http.MethodDelete,
		Path:          "/recipe-books/{id}",
		Summary:       "Delete a recipe book, keeping its recipes and variant groups",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID int64 `path:"id"`
	}) (*struct{}, error) {
		if err := books.Delete(ctx, domain.RecipeBookID(input.ID)); err != nil {
			return nil, recipeBookProblem(err)
		}
		return nil, nil
	})

	registerRecipeBookContents(api, books)
}

// registerRecipeBookContents adds the operations reading and changing what a
// recipe book holds.
func registerRecipeBookContents(api huma.API, books *app.RecipeBooks) {
	huma.Register(api, huma.Operation{
		OperationID: "get-recipe-book",
		Method:      http.MethodGet,
		Path:        "/recipe-books/{id}",
		Summary:     "Read a recipe book with its contents",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID int64 `path:"id"`
	}) (*recipeBookDocumentOutput, error) {
		book, err := books.Get(ctx, domain.RecipeBookID(input.ID))
		if err != nil {
			return nil, recipeBookProblem(err)
		}
		return &recipeBookDocumentOutput{Body: recipeBookDocument{ID: int64(book.ID), Name: book.Name, RecipeBookContents: toRecipeBookContents(book.Recipes, book.Groups)}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "add-recipe-to-recipe-book",
		Method:        http.MethodPut,
		Path:          "/recipe-books/{id}/recipes/{recipeId}",
		Summary:       "File a recipe in a recipe book",
		Description:   "Changes nothing when the recipe is already filed there. Its other books don't change.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound},
	}, func(ctx context.Context, input *recipeInBook) (*struct{}, error) {
		if err := books.AddRecipe(ctx, domain.RecipeBookID(input.ID), domain.RecipeID(input.RecipeID)); err != nil {
			return nil, recipeBookProblem(err)
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "remove-recipe-from-recipe-book",
		Method:        http.MethodDelete,
		Path:          "/recipe-books/{id}/recipes/{recipeId}",
		Summary:       "Take a recipe out of a recipe book, keeping it in the library",
		Description:   "Changes nothing when the recipe isn't filed there. Its other books don't change, and a variant stays in this one while its group is filed there.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound},
	}, func(ctx context.Context, input *recipeInBook) (*struct{}, error) {
		if err := books.RemoveRecipe(ctx, domain.RecipeBookID(input.ID), domain.RecipeID(input.RecipeID)); err != nil {
			return nil, recipeBookProblem(err)
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "add-variant-group-to-recipe-book",
		Method:        http.MethodPut,
		Path:          "/recipe-books/{id}/variant-groups/{groupId}",
		Summary:       "File a whole variant group in a recipe book",
		Description:   "The book then contains whichever recipes the group has at the time. Changes nothing when the group is already filed there.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound},
	}, func(ctx context.Context, input *variantGroupInBook) (*struct{}, error) {
		if err := books.AddVariantGroup(ctx, domain.RecipeBookID(input.ID), domain.VariantGroupID(input.GroupID)); err != nil {
			return nil, recipeBookProblem(err)
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "remove-variant-group-from-recipe-book",
		Method:        http.MethodDelete,
		Path:          "/recipe-books/{id}/variant-groups/{groupId}",
		Summary:       "Take a variant group out of a recipe book, keeping the group and its recipes",
		Description:   "Recipes that are also filed there on their own stay. Changes nothing when the group isn't filed there.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound},
	}, func(ctx context.Context, input *variantGroupInBook) (*struct{}, error) {
		if err := books.RemoveVariantGroup(ctx, domain.RecipeBookID(input.ID), domain.VariantGroupID(input.GroupID)); err != nil {
			return nil, recipeBookProblem(err)
		}
		return nil, nil
	})
}

// recipeInBook names a recipe and the book it is filed in.
type recipeInBook struct {
	ID       int64 `path:"id"`
	RecipeID int64 `path:"recipeId"`
}

// variantGroupInBook names a variant group and the book it is filed in.
type variantGroupInBook struct {
	ID      int64 `path:"id"`
	GroupID int64 `path:"groupId"`
}

// recipeBookProblem maps a use case's refusal to the status the contract gives
// it.
func recipeBookProblem(err error) error {
	switch {
	case errors.Is(err, app.ErrRecipeBookNotFound):
		return huma.Error404NotFound("There is no such recipe book.")
	case errors.Is(err, app.ErrRecipeNotFound):
		return huma.Error404NotFound("There is no such recipe.")
	case errors.Is(err, app.ErrVariantGroupNotFound):
		return huma.Error404NotFound("There is no such variant group.")
	case errors.Is(err, app.ErrRecipeBookNameTaken):
		const taken = "There is already a recipe book with that name."
		return huma.Error409Conflict(taken, &huma.ErrorDetail{Location: "name", Message: taken})
	case errors.Is(err, app.ErrRecipeBookNameEmpty):
		return huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{Location: "name", Message: "Enter a book name."})
	default:
		return err
	}
}
