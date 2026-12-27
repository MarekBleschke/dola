package app

import (
	"context"
	"errors"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// ErrRecipeNotInVariantGroup says a recipe can't be duplicated as a variant
// because it belongs to no variant group.
var ErrRecipeNotInVariantGroup = errors.New("recipe is not in a variant group")

// DuplicateAsVariant saves a copy of recipe id under name, in the same variant
// group, and returns it. The copy has the original's ingredients (with their
// food links), servings, description, tags and macro override; the original is
// left alone. The name follows the rules of any recipe's name. Repeated under
// the same key, it returns the copy made the first time, whatever has become of
// the original.
func (r *Recipes) DuplicateAsVariant(ctx context.Context, key requestkeys.Key, id domain.RecipeID, name string) (RecipeDocument, error) {
	content := struct {
		ID   domain.RecipeID
		Name string
	}{id, name}
	return r.createOnce(ctx, key, "duplicate-recipe-as-variant", content, func(ctx context.Context) (RecipeDocument, error) {
		return r.duplicateAsVariant(ctx, id, name)
	})
}

func (r *Recipes) duplicateAsVariant(ctx context.Context, id domain.RecipeID, name string) (RecipeDocument, error) {
	original, err := r.store.Recipe(ctx, id)
	if err != nil {
		return RecipeDocument{}, err
	}
	if original.VariantGroup == nil {
		return RecipeDocument{}, ErrRecipeNotInVariantGroup
	}
	draft := RecipeDraft{
		Name:          name,
		Servings:      &original.Servings,
		Tags:          original.Tags,
		MacroOverride: original.MacroOverride,
		Description:   original.Description,
		VariantGroup:  &original.VariantGroup.ID,
	}
	for _, ingredient := range original.Ingredients {
		copied := IngredientDraft{Amount: ingredient.Amount, Unit: ingredient.Unit, Name: ingredient.Name}
		if ingredient.Food != nil {
			copied.Food = FoodReference{ID: ingredient.Food.ID}
		} else {
			// An ingredient that is unlinked stays so, rather than linking by name.
			copied.Uncounted = true
		}
		draft.Ingredients = append(draft.Ingredients, copied)
	}
	return r.create(ctx, draft)
}
