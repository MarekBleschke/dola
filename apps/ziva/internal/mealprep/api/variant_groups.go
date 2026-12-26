package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// variantGroup is a variant group, and what a recipe shows of the group it
// belongs to.
type variantGroup struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type variantGroupsOutput struct {
	Body []variantGroup
}

type variantGroupOutput struct {
	Body variantGroup
}

// variantGroupName is what a client sends to name a group. Blank names are
// left for the use case to reject, so that every name problem reads the same.
type variantGroupName struct {
	Name string `json:"name"`
}

func toVariantGroup(group domain.VariantGroup) variantGroup {
	return variantGroup{ID: int64(group.ID), Name: group.Name}
}

// nullableVariantGroup is a variant group or null. Huma can't mark a struct
// field nullable, so the type gives its own schema, as nullableMacros does.
type nullableVariantGroup struct {
	value *variantGroup
}

func (n nullableVariantGroup) MarshalJSON() ([]byte, error) {
	return json.Marshal(n.value)
}

func (nullableVariantGroup) Schema(r huma.Registry) *huma.Schema {
	return &huma.Schema{OneOf: []*huma.Schema{
		r.Schema(reflect.TypeFor[variantGroup](), true, ""),
		{Type: huma.TypeNull},
	}}
}

// variantGroupOf is the group a recipe belongs to, or null for none.
func variantGroupOf(group *domain.VariantGroup) nullableVariantGroup {
	if group == nil {
		return nullableVariantGroup{}
	}
	shown := toVariantGroup(*group)
	return nullableVariantGroup{value: &shown}
}

// RegisterVariantGroups adds the variant group operations to the API, under
// meal prep's tag. Which group a recipe belongs to is saved with the recipe.
func RegisterVariantGroups(api huma.API, groups *app.VariantGroups) {
	registerVariantGroupDeletion(api, groups)
	huma.Register(api, huma.Operation{
		OperationID: "list-variant-groups",
		Method:      http.MethodGet,
		Path:        "/variant-groups",
		Summary:     "List the variant groups, empty ones included, sorted by name",
		Tags:        []string{tag},
	}, func(ctx context.Context, _ *struct{}) (*variantGroupsOutput, error) {
		list, err := groups.List(ctx)
		if err != nil {
			return nil, err
		}
		body := make([]variantGroup, 0, len(list))
		for _, group := range list {
			body = append(body, toVariantGroup(group))
		}
		return &variantGroupsOutput{Body: body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-variant-group",
		Method:        http.MethodPost,
		Path:          "/variant-groups",
		Summary:       "Create an empty variant group",
		Description:   "The name is trimmed and must be unique ignoring case.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Body variantGroupName
	}) (*variantGroupOutput, error) {
		created, err := groups.Create(ctx, input.Body.Name)
		if err != nil {
			return nil, variantGroupProblem(err)
		}
		return &variantGroupOutput{Body: toVariantGroup(created)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "rename-variant-group",
		Method:      http.MethodPatch,
		Path:        "/variant-groups/{id}",
		Summary:     "Rename a variant group, leaving its recipes' names alone",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		ID   int64 `path:"id"`
		Body variantGroupName
	}) (*variantGroupOutput, error) {
		renamed, err := groups.Rename(ctx, domain.VariantGroupID(input.ID), input.Body.Name)
		if err != nil {
			return nil, variantGroupProblem(err)
		}
		return &variantGroupOutput{Body: toVariantGroup(renamed)}, nil
	})
}

// variantGroupProblem maps a use case's refusal to the status the contract
// gives it.
func variantGroupProblem(err error) error {
	switch {
	case errors.Is(err, app.ErrVariantGroupNotFound):
		return huma.Error404NotFound("There is no such variant group.")
	case errors.Is(err, app.ErrVariantGroupNameTaken):
		const taken = "There is already a variant group with that name."
		return huma.Error409Conflict(taken, &huma.ErrorDetail{Location: "name", Message: taken})
	case errors.Is(err, app.ErrVariantGroupNameEmpty):
		return huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{Location: "name", Message: "Enter a group name."})
	default:
		return err
	}
}

// registerVariantGroupMembers adds the operations putting a recipe in a
// variant group and taking it out, which save the recipe.
func registerVariantGroupMembers(api huma.API, recipes *app.Recipes) {
	huma.Register(api, huma.Operation{
		OperationID: "add-recipe-to-variant-group",
		Method:      http.MethodPut,
		Path:        "/variant-groups/{id}/recipes/{recipeId}",
		Summary:     "Put a recipe in a variant group, moving it from any other",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID       int64 `path:"id"`
		RecipeID int64 `path:"recipeId"`
	}) (*recipeOutput, error) {
		group := domain.VariantGroupID(input.ID)
		return recipeGroupResult(recipes.SetVariantGroup(ctx, domain.RecipeID(input.RecipeID), &group))
	})

	huma.Register(api, huma.Operation{
		OperationID: "remove-recipe-from-variant-group",
		Method:      http.MethodDelete,
		Path:        "/variant-groups/{id}/recipes/{recipeId}",
		Summary:     "Make a recipe stand alone again, keeping it in the library",
		Description: "A group may be left with no recipes. Answers 404 when the recipe isn't in this group.",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID       int64 `path:"id"`
		RecipeID int64 `path:"recipeId"`
	}) (*recipeOutput, error) {
		document, err := recipes.Get(ctx, domain.RecipeID(input.RecipeID))
		if err == nil && (document.VariantGroup == nil || int64(document.VariantGroup.ID) != input.ID) {
			return nil, huma.Error404NotFound("The recipe is not in that variant group.")
		}
		if err != nil {
			return recipeResult(document, err)
		}
		return recipeGroupResult(recipes.SetVariantGroup(ctx, document.ID, nil))
	})
}

// recipeGroupResult is recipeResult for changing a recipe's group, where a
// group that is gone is a missing resource.
func recipeGroupResult(document app.RecipeDocument, err error) (*recipeOutput, error) {
	if errors.Is(err, app.ErrVariantGroupNotFound) {
		return nil, huma.Error404NotFound("There is no such variant group.")
	}
	return recipeResult(document, err)
}
