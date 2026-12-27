package app_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var (
	stew = domain.Recipe{ID: 5, Name: "Stew", Servings: 4, MacroOverride: &domain.Macros{Calories: 400, Protein: 30, Carbs: 20, Fat: 10}}
	oats = domain.Recipe{ID: 6, Name: "Oats", Servings: 1, MacroOverride: &domain.Macros{Calories: 300, Protein: 10, Carbs: 50, Fat: 5}}
)

func viewOf(t *testing.T, plan app.Plan, recipes ...domain.Recipe) app.PlanView {
	t.Helper()
	store := newFakePlanStore(plan)
	store.recipes = recipes
	view, err := plansOver(store).View(context.Background(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestAMealsMacrosAreScaledByItsServings(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Days: []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{
		{MealTypeID: 3, RecipeID: recipeID(5), Servings: 1.5},
	}}}}, stew)

	want := domain.Macros{Calories: 600, Protein: 45, Carbs: 30, Fat: 15}
	if got := view.Summary.Days[0].Meals[0].Macros; got != want {
		t.Errorf("meal macros = %+v, want %+v", got, want)
	}
}

func TestADaysMacrosAddUpItsMeals(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Days: []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{
		{MealTypeID: 1, RecipeID: recipeID(6), Servings: 2},
		{MealTypeID: 3, RecipeID: recipeID(5), Servings: 0.5},
	}}}}, stew, oats)

	want := domain.Macros{Calories: 800, Protein: 35, Carbs: 110, Fat: 15}
	if got := view.Summary.Days[0].Macros; got != want {
		t.Errorf("day macros = %+v, want %+v", got, want)
	}
}

func TestTheAverageSharesTheMacrosOverEveryDay(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: 3, RecipeID: recipeID(5), Servings: 3}}},
		{Label: "Tue", Meals: []app.PlanMeal{{MealTypeID: 3, RecipeID: recipeID(6), Servings: 1}}},
		{Label: "Wed"},
		{Label: "Thu", Meals: []app.PlanMeal{{MealTypeID: 3, PlaceholderName: "Takeaway", Servings: 2}}},
	}}, stew, oats)

	want := domain.Macros{Calories: 375, Protein: 25, Carbs: 27.5, Fat: 8.75}
	if got := view.Summary.AveragePerDay; got != want {
		t.Errorf("average = %+v, want %+v", got, want)
	}
}

func TestAPlaceholderCountsAsZero(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Days: []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{
		{MealTypeID: 3, PlaceholderName: "Takeaway", Servings: 2},
	}}}})

	day := view.Summary.Days[0]
	if day.Macros != (domain.Macros{}) {
		t.Errorf("day macros = %+v, want zero", day.Macros)
	}
	if meal := day.Meals[0]; meal.Name != "Takeaway" || meal.RecipeID != nil || meal.Servings != 2 {
		t.Errorf("meal = %+v, want the placeholder as it was planned", meal)
	}
}

func TestAViewNamesTheMealTypesAndFollowsTheirOrder(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Days: []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{
		{MealTypeID: 3, PlaceholderName: "Takeaway", Servings: 1},
		{MealTypeID: 1, PlaceholderName: "Toast", Servings: 1},
	}}}})

	meals := view.Summary.Days[0].Meals
	if meals[0].MealType != "Breakfast" || meals[1].MealType != "Dinner" {
		t.Errorf("meals = %+v, want Breakfast then Dinner", meals)
	}
}

func TestAViewOrdersNamesByTheInjectedCompare(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Days: []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{
		{MealTypeID: 1, RecipeID: recipeID(6), Servings: 1},
		{MealTypeID: 3, RecipeID: recipeID(5), Servings: 1},
	}}}})
	store.recipes = []domain.Recipe{stew, oats}
	backwards := func(a, b string) int { return strings.Compare(b, a) }

	view, err := app.NewPlans(store, seededMealTypes, noTransactions{}, nil, backwards, nil).View(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if got := view.Guide.Recipes[0].Name; got != "Stew" {
		t.Errorf("first guide recipe = %q, want Stew, which sorts first backwards", got)
	}
}

func TestAViewSaysWhichPlanItIs(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Name: "Week 45", Current: true, UpdatedAt: noon})

	if view.Plan.ID != 1 || view.Plan.Name != "Week 45" || !view.Plan.Current || !view.Plan.UpdatedAt.Equal(noon) {
		t.Errorf("plan = %+v, want the stored plan", view.Plan)
	}
}

func TestViewingAnUnknownPlanSaysItIsNotFound(t *testing.T) {
	_, err := plansOver(newFakePlanStore()).View(context.Background(), 7)

	if !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("View() error = %v, want ErrPlanNotFound", err)
	}
}

func TestCurrentViewFollowsTheManuallyChosenPlan(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Name: "Next"}, app.Plan{ID: 2, Name: "Cooking", Current: true, Days: []app.PlanDay{{Label: "Monday", Meals: []app.PlanMeal{{MealTypeID: 3, RecipeID: recipeID(5), Servings: 4}}}}})
	store.recipes = []domain.Recipe{stew}
	view, err := plansOver(store).CurrentView(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view == nil || view.Plan.ID != 2 || len(view.Guide.Recipes) != 1 || view.Summary.Days[0].Label != "Monday" {
		t.Fatalf("view = %+v, want Cooking with Monday and its recipe", view)
	}
}

func TestCurrentViewWithoutACurrentPlanIsNil(t *testing.T) {
	view, err := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "Next"})).CurrentView(context.Background())
	if err != nil || view != nil {
		t.Fatalf("CurrentView() = %+v, %v, want nil, nil", view, err)
	}
}

func TestCurrentViewReportsStorageFailure(t *testing.T) {
	store := newFakePlanStore()
	store.err = errors.New("storage unavailable")
	_, err := plansOver(store).CurrentView(context.Background())
	if !errors.Is(err, store.err) {
		t.Fatalf("error = %v, want %v", err, store.err)
	}
}

func TestThePrepGuideCombinesMealsIntoScaledBatchesInCookOrder(t *testing.T) {
	soup := domain.Recipe{ID: 7, Name: "Soup", Servings: 2, Ingredients: []domain.Ingredient{{Name: "Carrots", Amount: 1000, Unit: "g"}, {Name: "Salt", Amount: 0.25}}, Description: "## Simmer\nStir slowly."}
	view := viewOf(t, app.Plan{ID: 1, CookOrder: []domain.RecipeID{7}, Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: 1, RecipeID: recipeID(6), Servings: 1}, {MealTypeID: 3, RecipeID: recipeID(7), Servings: 1.5}}},
		{Label: "Tue", Meals: []app.PlanMeal{{MealTypeID: 1, RecipeID: recipeID(5), Servings: 4}, {MealTypeID: 3, RecipeID: recipeID(7), Servings: 1.5}}},
		{Label: "Wed", Meals: []app.PlanMeal{{MealTypeID: 3, PlaceholderName: "Takeaway", Servings: 1}}},
	}}, stew, oats, soup)

	want := []domain.GuideRecipe{
		{RecipeID: 7, Name: "Soup", Placed: true, TotalServings: 3, ServingCount: 2, Leftovers: true, Ingredients: []domain.Ingredient{{Name: "Carrots", Amount: 1500, Unit: "g"}, {Name: "Salt", Amount: 0.375}}, Description: "## Simmer\nStir slowly."},
		{RecipeID: 6, Name: "Oats", TotalServings: 1, ServingCount: 1, Ingredients: []domain.Ingredient{}},
		{RecipeID: 5, Name: "Stew", TotalServings: 4, ServingCount: 4, Ingredients: []domain.Ingredient{}},
	}
	if !reflect.DeepEqual(view.Guide.Recipes, want) {
		t.Errorf("guide recipes = %#v, want %#v", view.Guide.Recipes, want)
	}
}

func TestGroceriesMergeCaseInsensitiveNamesAndOnlyBaseUnitsWithRecipeShares(t *testing.T) {
	soup := domain.Recipe{ID: 7, Name: "Soup", Servings: 2, Ingredients: []domain.Ingredient{
		{Name: "CARROTS", Amount: 1, Unit: "kg"}, {Name: "Milk", Amount: 1, Unit: "L"}, {Name: "Salt", Amount: 1, Unit: "tsp"},
	}}
	salad := domain.Recipe{ID: 8, Name: "Salad", Servings: 1, Ingredients: []domain.Ingredient{
		{Name: "carrots", Amount: 250, Unit: "g"}, {Name: "milk", Amount: 100, Unit: "ml"}, {Name: "Salt", Amount: 1, Unit: "tbsp"}, {Name: "Salt", Amount: 1, Unit: "G"},
	}}
	view := viewOf(t, oneDay(
		app.PlanMeal{MealTypeID: breakfast, RecipeID: recipeID(7), Servings: 1},
		app.PlanMeal{MealTypeID: dinner, RecipeID: recipeID(7), Servings: 1},
		app.PlanMeal{MealTypeID: dinner, RecipeID: recipeID(8), Servings: 1},
		app.PlanMeal{MealTypeID: dinner, PlaceholderName: "Takeaway", Servings: 1},
	), soup, salad)
	want := []domain.GroceryItem{
		{Name: "carrots", Amount: 1250, Unit: "g", Recipes: []domain.RecipeShare{{RecipeID: 8, RecipeName: "Salad", Amount: 250, Unit: "g"}, {RecipeID: 7, RecipeName: "Soup", Amount: 1000, Unit: "g"}}},
		{Name: "milk", Amount: 1100, Unit: "ml", Recipes: []domain.RecipeShare{{RecipeID: 8, RecipeName: "Salad", Amount: 100, Unit: "ml"}, {RecipeID: 7, RecipeName: "Soup", Amount: 1000, Unit: "ml"}}},
		{Name: "salt", Amount: 1, Unit: "G", Recipes: []domain.RecipeShare{{RecipeID: 8, RecipeName: "Salad", Amount: 1, Unit: "G"}}},
		{Name: "salt", Amount: 1, Unit: "tbsp", Recipes: []domain.RecipeShare{{RecipeID: 8, RecipeName: "Salad", Amount: 1, Unit: "tbsp"}}},
		{Name: "salt", Amount: 1, Unit: "tsp", Recipes: []domain.RecipeShare{{RecipeID: 7, RecipeName: "Soup", Amount: 1, Unit: "tsp"}}},
	}
	if !reflect.DeepEqual(view.Groceries.Items, want) {
		t.Errorf("groceries = %#v, want %#v", view.Groceries.Items, want)
	}
}
