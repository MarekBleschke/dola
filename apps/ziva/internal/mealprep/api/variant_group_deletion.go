package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// variantGroupDeletion is what deleting a variant group would touch.
type variantGroupDeletion struct {
	RecipeCount          int `json:"recipeCount" doc:"How many recipes are in the group"`
	PlaceholderMealCount int `json:"placeholderMealCount" doc:"How many plan meals would become placeholders if the group's recipes were deleted with it"`
}

type variantGroupDeletionOutput struct {
	Body variantGroupDeletion
}

// registerVariantGroupDeletion adds deleting a variant group, and its preview.
func registerVariantGroupDeletion(api huma.API, groups *app.VariantGroups) {
	huma.Register(api, huma.Operation{
		OperationID: "preview-variant-group-deletion",
		Method:      http.MethodGet,
		Path:        "/variant-groups/{id}/deletion",
		Summary:     "Tell what deleting a variant group would touch",
		Tags:        []string{tag},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *struct {
		ID int64 `path:"id"`
	}) (*variantGroupDeletionOutput, error) {
		deletion, err := groups.DeletionPreview(ctx, domain.VariantGroupID(input.ID))
		if err != nil {
			return nil, variantGroupProblem(err)
		}
		return &variantGroupDeletionOutput{Body: variantGroupDeletion{
			RecipeCount:          deletion.RecipeCount,
			PlaceholderMealCount: deletion.PlaceholderMealCount,
		}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "delete-variant-group",
		Method:      http.MethodDelete,
		Path:        "/variant-groups/{id}",
		Summary:     "Delete a variant group, ungrouping or deleting its recipes",
		Description: "With mode ungroup the group's recipes stay in the library, standing alone, and plans are unchanged. " +
			"With mode delete-recipes each recipe is deleted as by hand: its plan meals become placeholders keeping its name. " +
			"It all happens in one transaction. A group with no recipes needs no mode.",
		Tags:          []string{tag},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		ID   int64  `path:"id"`
		Mode string `query:"mode" enum:"ungroup,delete-recipes" doc:"What becomes of the group's recipes; required when it has any"`
	}) (*struct{}, error) {
		err := groups.Delete(ctx, domain.VariantGroupID(input.ID), app.GroupDeletionMode(input.Mode))
		if errors.Is(err, app.ErrVariantGroupDeletionMode) {
			return nil, huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{
				Location: "query.mode", Message: "Choose whether to ungroup the group's recipes or delete them.",
			})
		}
		if err != nil {
			return nil, variantGroupProblem(err)
		}
		return nil, nil
	})
}
