package command

import (
	"context"
	"errors"

	intakeapp "github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	intakedomain "github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	mealprepapp "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	mealprepdomain "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// intakeRecipes is intake's recipe read port, answered by meal prep's recipe
// use cases. A recipe's effective macros (its override, else what its linked
// ingredients count to) are meal prep's rule, so intake asks meal prep for them
// rather than repeating the counting in SQL. Only this layer sees both modules.
type intakeRecipes struct {
	recipes *mealprepapp.Recipes
}

var _ intakeapp.RecipeReader = intakeRecipes{}

// FindRecipes returns what meal prep's recipe search finds for query.
// Each carries its variant group and whether its own name matched.
func (r intakeRecipes) FindRecipes(ctx context.Context, query string) ([]intakeapp.FoundRecipe, error) {
	hits, err := r.recipes.Search(ctx, query)
	if err != nil {
		return nil, err
	}
	found := make([]intakeapp.FoundRecipe, 0, len(hits))
	for _, hit := range hits {
		macros, known := hit.Macros()
		recipe := intakeapp.FoundRecipe{Recipe: toIntakeRecipe(hit.ID, hit.Name, macros, known), OwnName: hit.OwnName}
		if group := hit.VariantGroup; group != nil {
			recipe.VariantGroup = &intakeapp.VariantGroup{ID: int64(group.ID), Name: group.Name}
		}
		found = append(found, recipe)
	}
	return found, nil
}

// Recipe returns one recipe with its macros per serving as they are now.
func (r intakeRecipes) Recipe(ctx context.Context, id intakedomain.RecipeID) (intakedomain.Recipe, error) {
	document, err := r.recipes.Get(ctx, mealprepdomain.RecipeID(id))
	if errors.Is(err, mealprepapp.ErrRecipeNotFound) {
		return intakedomain.Recipe{}, intakeapp.ErrRecipeNotFound
	}
	if err != nil {
		return intakedomain.Recipe{}, err
	}
	macros, known := document.Macros()
	return toIntakeRecipe(document.ID, document.Name, macros, known), nil
}

func toIntakeRecipe(id mealprepdomain.RecipeID, name string, macros mealprepdomain.Macros, known bool) intakedomain.Recipe {
	recipe := intakedomain.Recipe{ID: intakedomain.RecipeID(id), Name: name}
	if known {
		recipe.Macros = &intakedomain.Macros{Calories: macros.Calories, Protein: macros.Protein, Carbs: macros.Carbs, Fat: macros.Fat}
	}
	return recipe
}
