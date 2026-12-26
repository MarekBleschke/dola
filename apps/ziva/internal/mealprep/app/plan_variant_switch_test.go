package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestSwitchingAMealToASiblingVariantKeepsItsMealTypeAndServings(t *testing.T) {
	porridge := &domain.VariantGroup{ID: 1, Name: "Owsianka"}
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week", UpdatedAt: noon.Add(-time.Hour), Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: 2, RecipeID: recipeID(5), Servings: 1.5}}},
	}})
	store.recipes = []domain.Recipe{
		{ID: 5, Name: "Owsianka z bananem", Servings: 1, MacroOverride: &domain.Macros{Calories: 450}, VariantGroup: porridge},
		{ID: 6, Name: "Owsianka z jabłkiem", Servings: 1, MacroOverride: &domain.Macros{Calories: 380}, VariantGroup: porridge},
	}
	plans := plansOver(store)
	plan, err := plans.Get(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	plan.Days[0].Meals[0].RecipeID = recipeID(6)
	if _, err := plans.Save(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	view, err := plans.View(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	meal := view.Plan.Days[0].Meals[0]
	if meal.RecipeID == nil || *meal.RecipeID != 6 || meal.MealTypeID != 2 || meal.Servings != 1.5 {
		t.Errorf("meal = %+v, want recipe 6 at lunch for 1.5 servings", meal)
	}
	if got := view.Summary.Days[0].Macros.Calories; got != 570 {
		t.Errorf("Monday's kcal = %v, want 570 (1.5 × 380)", got)
	}
}
