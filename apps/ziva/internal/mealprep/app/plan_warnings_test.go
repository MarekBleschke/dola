package app_test

import (
	"context"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// The ids of two seeded meal types.
const (
	breakfast = 1
	dinner    = 3
)

var (
	bread = domain.Recipe{ID: 7, Name: "Bread", Servings: 1, MacroOverride: &domain.Macros{}, Ingredients: []domain.Ingredient{
		{Amount: 1, Unit: "tbsp", Name: "yeast"},
		{Amount: 2, Unit: "Cups", Name: "Flour"},
	}}
	cake = domain.Recipe{ID: 8, Name: "Cake", Servings: 1, MacroOverride: &domain.Macros{}, Ingredients: []domain.Ingredient{
		{Amount: 1, Unit: "cups", Name: "flour"},
	}}
)

func raised(code diagnostics.Code, location domain.Location, message string) domain.Warning {
	return domain.Warning{Severity: diagnostics.Warning, Code: code, Location: location, Message: message}
}

func assertRaised(t *testing.T, got []domain.Warning, want ...domain.Warning) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("warnings = %+v, want %+v", got, want)
	}
}

func oneDay(meals ...app.PlanMeal) app.Plan {
	return app.Plan{ID: 1, Days: []app.PlanDay{{Label: "Mon", Meals: meals}}}
}

func TestAPlaceholderMealRaisesAWarningAtItsPlaceInThePlan(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: breakfast, RecipeID: recipeID(6), Servings: 1}}},
		{Label: "Tue", Meals: []app.PlanMeal{
			{MealTypeID: breakfast, RecipeID: recipeID(6), Servings: 1},
			{MealTypeID: dinner, PlaceholderName: "Takeaway", Servings: 2},
		}},
	}}, oats)

	assertRaised(t, view.Warnings, raised(
		domain.CodePlaceholderMeal,
		domain.Location{Day: domain.Some(1), Meal: domain.Some(1)},
		`placeholder meal "Takeaway" has no recipe`,
	))
}

func TestEveryPlaceholderMealRaisesItsOwnWarning(t *testing.T) {
	view := viewOf(t, oneDay(
		app.PlanMeal{MealTypeID: breakfast, PlaceholderName: "Takeaway", Servings: 1},
		app.PlanMeal{MealTypeID: dinner, PlaceholderName: "Takeaway", Servings: 1},
	))

	message := `placeholder meal "Takeaway" has no recipe`
	assertRaised(t, view.Warnings,
		raised(domain.CodePlaceholderMeal, domain.Location{Day: domain.Some(0), Meal: domain.Some(0)}, message),
		raised(domain.CodePlaceholderMeal, domain.Location{Day: domain.Some(0), Meal: domain.Some(1)}, message),
	)
}

func TestTotalServingsThatAreNotAMultipleOfTheRecipesRaiseLeftovers(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: dinner, RecipeID: recipeID(5), Servings: 2}}},
		{Label: "Tue", Meals: []app.PlanMeal{{MealTypeID: dinner, RecipeID: recipeID(5), Servings: 3}}},
	}}, stew)

	assertRaised(t, view.Warnings, raised(
		domain.CodeLeftovers,
		domain.Location{RecipeID: domain.Some[domain.RecipeID](5), Day: domain.Some(0), Meal: domain.Some(0)},
		"Stew: total servings (5) is not a multiple of the recipe's servings (4)",
	))
}

func TestServingsThatAddUpToAMultipleLeaveNoLeftovers(t *testing.T) {
	view := viewOf(t, app.Plan{ID: 1, Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: dinner, RecipeID: recipeID(5), Servings: 1.5}}},
		{Label: "Tue", Meals: []app.PlanMeal{{MealTypeID: dinner, RecipeID: recipeID(5), Servings: 6.5}}},
	}}, stew)

	assertRaised(t, view.Warnings)
}

func TestAUnitDifferingOnlyInCaseRaisesAClashAtTheIngredient(t *testing.T) {
	view := viewOf(t, oneDay(
		app.PlanMeal{MealTypeID: breakfast, RecipeID: recipeID(8), Servings: 1},
		app.PlanMeal{MealTypeID: dinner, RecipeID: recipeID(7), Servings: 1},
	), bread, cake)

	assertRaised(t, view.Warnings, raised(
		domain.CodeUnitCaseClash,
		domain.Location{
			RecipeID:   domain.Some[domain.RecipeID](7),
			Day:        domain.Some(0),
			Meal:       domain.Some(1),
			Ingredient: domain.Some(1),
		},
		`ingredient name "flour" appears with units "Cups" and "cups", which differ only in capitalisation; they are listed separately`,
	))
}

// The stored meals are out of order until they are read, so the indexes have to be
// those of the document Get returns.
func TestAWarningsIndexesPointIntoThePlanDocument(t *testing.T) {
	store := newFakePlanStore(oneDay(
		app.PlanMeal{MealTypeID: dinner, RecipeID: recipeID(6), Servings: 1},
		app.PlanMeal{MealTypeID: breakfast, PlaceholderName: "Takeaway", Servings: 1},
	))
	store.recipes = []domain.Recipe{oats}
	plans := plansOver(store)

	view, err := plans.View(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	document, err := plans.Get(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	location := view.Warnings[0].Location
	day, _ := location.Day.Get()
	meal, _ := location.Meal.Get()
	if got := document.Days[day].Meals[meal].PlaceholderName; got != "Takeaway" {
		t.Errorf("the warning points at %q, want Takeaway", got)
	}
}

func TestAListedPlansWarningCountMatchesItsView(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{
			{MealTypeID: dinner, RecipeID: recipeID(7), Servings: 1},
			{MealTypeID: breakfast, PlaceholderName: "Takeaway", Servings: 1},
		}},
		{Label: "Tue", Meals: []app.PlanMeal{
			{MealTypeID: dinner, RecipeID: recipeID(8), Servings: 1},
			{MealTypeID: breakfast, RecipeID: recipeID(5), Servings: 3},
		}},
	}})
	store.recipes = []domain.Recipe{stew, bread, cake}
	plans := plansOver(store)

	view, err := plans.View(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	list, err := plans.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if len(view.Warnings) != 3 {
		t.Fatalf("warnings = %+v, want a placeholder, leftovers and a clash", view.Warnings)
	}
	if got := list[0].WarningCount; got != 3 {
		t.Errorf("warning count = %d, want 3", got)
	}
}

func TestAPlanWithEveryWarningStillSaves(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week"})
	store.recipes = []domain.Recipe{stew, bread, cake}
	plans := plansOver(store)
	warned := oneDay(
		app.PlanMeal{MealTypeID: breakfast, PlaceholderName: "Takeaway", Servings: 1},
		app.PlanMeal{MealTypeID: dinner, RecipeID: recipeID(5), Servings: 3},
		app.PlanMeal{MealTypeID: dinner, RecipeID: recipeID(7), Servings: 1},
		app.PlanMeal{MealTypeID: dinner, RecipeID: recipeID(8), Servings: 1},
	)
	warned.Name, warned.Revision = "Week", 1

	saved, err := plans.Save(context.Background(), warned)
	if err != nil {
		t.Fatalf("Save() error = %v, want warnings not to block it", err)
	}

	if saved.Revision != 2 {
		t.Errorf("revision = %d, want 2", saved.Revision)
	}
	view, err := plans.View(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Warnings) != 3 {
		t.Errorf("warnings = %+v, want all three on the saved plan", view.Warnings)
	}
}
