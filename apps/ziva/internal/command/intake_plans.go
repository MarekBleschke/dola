package command

import (
	"context"
	"errors"

	intakeapp "github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	intakedomain "github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	mealprepapp "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

// intakePlans is intake's plan read port, answered by meal prep's plan use
// cases, with each recipe meal's recipe read through intakeRecipes so that it
// carries meal prep's effective macros per serving.
type intakePlans struct {
	plans   *mealprepapp.Plans
	recipes intakeRecipes
}

var _ intakeapp.PlanReader = intakePlans{}

// Plan returns one plan with its days and meals in meal prep's order.
func (p intakePlans) Plan(ctx context.Context, id intakedomain.PlanID) (intakedomain.Plan, error) {
	plan, err := p.plans.Get(ctx, int64(id))
	if errors.Is(err, mealprepapp.ErrPlanNotFound) {
		return intakedomain.Plan{}, intakeapp.ErrPlanNotFound
	}
	if err != nil {
		return intakedomain.Plan{}, err
	}
	recipes := map[intakedomain.RecipeID]*intakedomain.Recipe{}
	out := intakedomain.Plan{ID: id, Name: plan.Name, Days: make([]intakedomain.PlanDay, 0, len(plan.Days))}
	for _, day := range plan.Days {
		copied := intakedomain.PlanDay{ID: intakedomain.PlanDayID(day.ID), Label: day.Label, Meals: make([]intakedomain.PlanMeal, 0, len(day.Meals))}
		for _, meal := range day.Meals {
			planMeal := intakedomain.PlanMeal{
				MealTypeID: intakedomain.MealTypeID(meal.MealTypeID), PlaceholderName: meal.PlaceholderName, Servings: meal.Servings,
			}
			if meal.RecipeID != nil {
				recipeID := intakedomain.RecipeID(*meal.RecipeID)
				if recipes[recipeID] == nil {
					recipe, err := p.recipes.Recipe(ctx, recipeID)
					if err != nil {
						return intakedomain.Plan{}, err
					}
					recipes[recipeID] = &recipe
				}
				planMeal.Recipe = recipes[recipeID]
			}
			copied.Meals = append(copied.Meals, planMeal)
		}
		out.Days = append(out.Days, copied)
	}
	return out, nil
}
