package store_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

var _ app.RecipeStore = (*store.Recipes)(nil)

func lentilSoup() domain.Recipe {
	return domain.Recipe{
		Name:          "Lentil soup",
		Servings:      1.5,
		Tags:          []string{"soup", "vegan"},
		MacroOverride: &domain.Macros{Calories: 320.5, Protein: 18, Carbs: 45, Fat: 6},
		Ingredients: []domain.Ingredient{
			{Amount: 500, Unit: "g", Name: "lentils"},
			{Amount: 2, Name: "lemons"},
			{Amount: 1, Unit: "tbsp", Name: "cumin"},
		},
		Description: "Simmer **slowly**.",
	}
}

func TestARecipeIsStoredWhole(t *testing.T) {
	ctx := context.Background()
	recipes := store.NewRecipes(open(t))

	created, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	got, err := recipes.Recipe(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := lentilSoup()
	want.ID = created.ID
	if !reflect.DeepEqual(got.Recipe, want) {
		t.Errorf("Recipe() = %+v, want %+v", got.Recipe, want)
	}
	if got.Revision != 1 {
		t.Errorf("Revision = %d, want 1", got.Revision)
	}
	if got.UsedBy == nil || len(got.UsedBy) != 0 {
		t.Errorf("UsedBy = %#v, want an empty list", got.UsedBy)
	}
}

func TestClearingTheMacroOverrideLeavesNone(t *testing.T) {
	ctx := context.Background()
	recipes := store.NewRecipes(open(t))
	created, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	cleared := created.Recipe
	cleared.MacroOverride = nil
	if _, err := recipes.UpdateRecipe(ctx, cleared, created.Revision); err != nil {
		t.Fatal(err)
	}

	got, err := recipes.Recipe(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.MacroOverride != nil {
		t.Errorf("MacroOverride = %+v, want none", *got.MacroOverride)
	}
}

func TestARecipeWithoutTagsOrIngredientsReadsBackEmptyNotNil(t *testing.T) {
	ctx := context.Background()
	recipes := store.NewRecipes(open(t))

	created, err := recipes.CreateRecipe(ctx, domain.Recipe{Name: "Water", Servings: 1})
	if err != nil {
		t.Fatal(err)
	}

	if created.Tags == nil || created.Ingredients == nil {
		t.Errorf("Tags = %#v, Ingredients = %#v, want empty lists", created.Tags, created.Ingredients)
	}
}

func TestUpdatingReplacesEveryPartOfARecipe(t *testing.T) {
	ctx := context.Background()
	recipes := store.NewRecipes(open(t))
	created, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	want := domain.Recipe{
		ID:            created.ID,
		Name:          "Dal",
		Servings:      6,
		Tags:          []string{"indian"},
		MacroOverride: &domain.Macros{Calories: 300},
		Ingredients:   []domain.Ingredient{{Amount: 1, Unit: "kg", Name: "red lentils"}},
		Description:   "Stir.",
	}
	if _, err := recipes.UpdateRecipe(ctx, want, created.Revision); err != nil {
		t.Fatal(err)
	}

	got, err := recipes.Recipe(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Recipe, want) {
		t.Errorf("Recipe() = %+v, want %+v", got.Recipe, want)
	}
}

func TestEverySaveMovesTheRevisionOn(t *testing.T) {
	ctx := context.Background()
	recipes := store.NewRecipes(open(t))
	created, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	got, err := recipes.UpdateRecipe(ctx, created.Recipe, created.Revision)
	if err != nil {
		t.Fatal(err)
	}

	if got.Revision != created.Revision+1 {
		t.Errorf("Revision = %d, want %d", got.Revision, created.Revision+1)
	}
}

func TestAnUpdateFromAnOldRevisionLeavesTheNewerRecipeIntact(t *testing.T) {
	ctx := context.Background()
	recipes := store.NewRecipes(open(t))
	created, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	newer := created.Recipe
	newer.Name = "Dal"
	newer.Tags = []string{"indian"}
	newer.Ingredients = []domain.Ingredient{{Amount: 1, Unit: "kg", Name: "red lentils"}}
	if _, err := recipes.UpdateRecipe(ctx, newer, created.Revision); err != nil {
		t.Fatal(err)
	}

	stale := created.Recipe
	stale.Name = "Stale soup"
	stale.Tags = []string{"stale"}
	stale.Ingredients = nil
	_, err = recipes.UpdateRecipe(ctx, stale, created.Revision)

	if !errors.Is(err, app.ErrStaleRecipe) {
		t.Fatalf("UpdateRecipe() error = %v, want ErrStaleRecipe", err)
	}
	got, err := recipes.Recipe(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Recipe, newer) {
		t.Errorf("Recipe() = %+v, want %+v", got.Recipe, newer)
	}
	if got.Revision != 2 {
		t.Errorf("Revision = %d, want 2", got.Revision)
	}
}

func TestAMissingRecipeIsNotFound(t *testing.T) {
	ctx := context.Background()
	recipes := store.NewRecipes(open(t))

	if _, err := recipes.Recipe(ctx, 99); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Errorf("Recipe() error = %v, want ErrRecipeNotFound", err)
	}
	missing := lentilSoup()
	missing.ID = 99
	if _, err := recipes.UpdateRecipe(ctx, missing, 1); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Errorf("UpdateRecipe() error = %v, want ErrRecipeNotFound", err)
	}
}

func TestARecipeListsThePlansThatUseIt(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	recipes := store.NewRecipes(db)
	created, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	exec(t, db, `INSERT INTO mealprep_plans (id, name) VALUES (1, 'Week one'), (2, 'Week two'), (3, 'Unrelated')`)
	exec(t, db, `INSERT INTO mealprep_plan_days (id, plan_id, position, label)
		VALUES (1, 1, 0, 'Monday'), (2, 1, 1, 'Tuesday'), (3, 2, 0, 'Monday'), (4, 3, 0, 'Monday')`)
	exec(t, db, `INSERT INTO mealprep_plan_meals (day_id, position, meal_type_id, recipe_id, placeholder_name, servings) VALUES
		(1, 0, 1, 1, NULL, 1),
		(2, 0, 1, 1, NULL, 1),
		(3, 0, 1, 1, NULL, 1),
		(4, 0, 1, NULL, 'Toast', 1)`)

	got, err := recipes.Recipe(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}

	want := []app.RecipeUse{
		{PlanID: 1, PlanName: "Week one", MealCount: 2},
		{PlanID: 2, PlanName: "Week two", MealCount: 1},
	}
	if !reflect.DeepEqual(got.UsedBy, want) {
		t.Errorf("UsedBy = %+v, want %+v", got.UsedBy, want)
	}
}

func TestTheLibrarySummarisesEveryRecipe(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	recipes := store.NewRecipes(db)
	soup, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	bare, err := recipes.CreateRecipe(ctx, domain.Recipe{Name: "Toast", Servings: 1})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, db, `INSERT INTO mealprep_plans (id, name) VALUES (1, 'Week one'), (2, 'Week two'), (3, 'Unrelated')`)
	exec(t, db, `INSERT INTO mealprep_plan_days (id, plan_id, position, label)
		VALUES (1, 1, 0, 'Monday'), (2, 1, 1, 'Tuesday'), (3, 2, 0, 'Monday'), (4, 3, 0, 'Monday')`)
	exec(t, db, `INSERT INTO mealprep_plan_meals (day_id, position, meal_type_id, recipe_id, placeholder_name, servings) VALUES
		(1, 0, 1, 1, NULL, 1),
		(1, 1, 2, 1, NULL, 1),
		(2, 0, 1, 1, NULL, 1),
		(3, 0, 1, 1, NULL, 1),
		(4, 0, 1, NULL, 'Toast', 1)`)

	got, err := recipes.ListRecipes(ctx)
	if err != nil {
		t.Fatal(err)
	}

	want := []app.RecipeSummary{
		{
			ID:              soup.ID,
			Name:            "Lentil soup",
			Servings:        1.5,
			Tags:            []string{"soup", "vegan"},
			MacroOverride:   &domain.Macros{Calories: 320.5, Protein: 18, Carbs: 45, Fat: 6},
			Ingredients:     lentilSoup().Ingredients,
			IngredientCount: 3,
			UsedByPlanCount: 2,
		},
		{ID: bare.ID, Name: "Toast", Servings: 1, Tags: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ListRecipes() = %+v, want %+v", got, want)
	}
}

func TestAnEmptyLibraryIsNotNil(t *testing.T) {
	got, err := store.NewRecipes(open(t)).ListRecipes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("ListRecipes() = %#v, want an empty list", got)
	}
}

func TestDeletingAUsedRecipePreservesMealsAndAdvancesOnlyAffectedPlans(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	recipes := store.NewRecipes(db)
	plans := store.NewPlans(db)
	recipe, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	other, err := recipes.CreateRecipe(ctx, domain.Recipe{Name: "Bread", Servings: 1})
	if err != nil {
		t.Fatal(err)
	}
	plan := created(t, plans, "Week")
	meal := app.PlanMeal{MealTypeID: mealTypeID(t, db, "Lunch"), RecipeID: &recipe.ID, Servings: 1.5}
	plan.Days = []app.PlanDay{{Label: "Monday", Meals: []app.PlanMeal{meal, meal, {MealTypeID: meal.MealTypeID, RecipeID: &other.ID, Servings: 2}}}}
	plan.CookOrder = []domain.RecipeID{recipe.ID, other.ID}
	before, err := plans.SavePlan(ctx, plan)
	if err != nil {
		t.Fatal(err)
	}
	unrelated := created(t, plans, "Other")
	if err := recipes.DeleteRecipe(ctx, recipe.ID); err != nil {
		t.Fatal(err)
	}
	got, err := plans.GetPlan(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != before.Revision+1 || !got.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("changed metadata: %+v", got)
	}
	for _, meal := range got.Days[0].Meals[:2] {
		if meal.RecipeID != nil || meal.PlaceholderName != "Lentil soup" || meal.Servings != 1.5 {
			t.Fatalf("meal: %+v", meal)
		}
	}
	if !reflect.DeepEqual(got.CookOrder, []domain.RecipeID{other.ID}) || got.Days[0].Meals[2].RecipeID == nil {
		t.Fatalf("unrelated recipe lost: %+v", got)
	}
	untouched, err := plans.GetPlan(ctx, unrelated.ID)
	if err != nil || !reflect.DeepEqual(untouched, unrelated) {
		t.Fatalf("unrelated: %+v, %v", untouched, err)
	}
	if _, err := recipes.Recipe(ctx, recipe.ID); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Fatalf("deleted recipe: %v", err)
	}
	if err := recipes.DeleteRecipe(ctx, recipe.ID); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Fatalf("unknown delete: %v", err)
	}
}
