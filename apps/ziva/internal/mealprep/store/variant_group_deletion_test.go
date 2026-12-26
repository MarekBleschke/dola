package store_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

// groupedWeek stores the Owsianka group with two recipes, a recipe outside it,
// and a plan using all three, the banana variant twice.
type groupedWeek struct {
	db            *sql.DB
	groups        *store.VariantGroups
	recipes       *store.Recipes
	plans         *store.Plans
	group         domain.VariantGroup
	banana, apple app.RecipeDocument
	other         app.RecipeDocument
	plan          app.Plan
}

func newGroupedWeek(t *testing.T) groupedWeek {
	t.Helper()
	ctx := context.Background()
	w := groupedWeek{db: open(t)}
	w.groups = store.NewVariantGroups(w.db)
	w.recipes = store.NewRecipes(w.db)
	w.plans = store.NewPlans(w.db)
	var err error
	if w.group, err = w.groups.CreateVariantGroup(ctx, "Owsianka"); err != nil {
		t.Fatal(err)
	}
	save := func(name string, group *domain.VariantGroup) app.RecipeDocument {
		recipe := lentilSoup()
		recipe.Name = name
		recipe.VariantGroup = group
		saved, err := w.recipes.CreateRecipe(ctx, recipe)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	w.banana = save("Owsianka z bananem", &w.group)
	w.apple = save("Owsianka z jabłkiem", &w.group)
	w.other = save("Lentil soup", nil)
	plan := created(t, w.plans, "Week")
	lunch := mealTypeID(t, w.db, "Lunch")
	plan.Days = []app.PlanDay{{Label: "Monday", Meals: []app.PlanMeal{
		{MealTypeID: lunch, RecipeID: &w.banana.ID, Servings: 1},
		{MealTypeID: lunch, RecipeID: &w.banana.ID, Servings: 2},
		{MealTypeID: lunch, RecipeID: &w.other.ID, Servings: 1},
	}}}
	plan.CookOrder = []domain.RecipeID{w.banana.ID, w.other.ID}
	if w.plan, err = w.plans.SavePlan(ctx, plan); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestTheDeletionPreviewCountsTheGroupsRecipesAndTheirPlanMeals(t *testing.T) {
	w := newGroupedWeek(t)

	got, err := w.groups.VariantGroupDeletion(context.Background(), w.group.ID)

	if err != nil {
		t.Fatal(err)
	}
	if want := (app.VariantGroupDeletion{RecipeCount: 2, PlaceholderMealCount: 2}); got != want {
		t.Errorf("preview = %+v, want %+v", got, want)
	}
	if _, err := w.groups.VariantGroupDeletion(context.Background(), 404); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("previewing an unknown group = %v, want ErrVariantGroupNotFound", err)
	}
}

func TestDeletingAVariantGroupAndUngroupingClearsMembershipAndLeavesPlansAlone(t *testing.T) {
	ctx := context.Background()
	w := newGroupedWeek(t)

	if err := w.groups.DeleteVariantGroup(ctx, w.group.ID, app.UngroupRecipes); err != nil {
		t.Fatal(err)
	}

	for _, before := range []app.RecipeDocument{w.banana, w.apple} {
		got, err := w.recipes.Recipe(ctx, before.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.VariantGroup != nil || got.Revision != before.Revision+1 {
			t.Errorf("%s = group %+v at revision %d, want none at %d", got.Name, got.VariantGroup, got.Revision, before.Revision+1)
		}
	}
	if plan, _ := w.plans.GetPlan(ctx, w.plan.ID); plan.Revision != w.plan.Revision {
		t.Errorf("plan revision = %d, want it unchanged at %d", plan.Revision, w.plan.Revision)
	}
	if groups, _ := w.groups.ListVariantGroups(ctx); len(groups) != 0 {
		t.Errorf("groups = %+v, want none", groups)
	}
	if err := w.groups.DeleteVariantGroup(ctx, w.group.ID, app.UngroupRecipes); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("deleting it again = %v, want ErrVariantGroupNotFound", err)
	}
}

func TestDeletingAVariantGroupWithItsRecipesLeavesNamedPlaceholdersInTheirMeals(t *testing.T) {
	ctx := context.Background()
	w := newGroupedWeek(t)

	if err := w.groups.DeleteVariantGroup(ctx, w.group.ID, app.DeleteRecipes); err != nil {
		t.Fatal(err)
	}

	plan, err := w.plans.GetPlan(ctx, w.plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, meal := range plan.Days[0].Meals[:2] {
		if meal.RecipeID != nil || meal.PlaceholderName != "Owsianka z bananem" {
			t.Errorf("meal = %+v, want a placeholder named Owsianka z bananem", meal)
		}
	}
	if meal := plan.Days[0].Meals[2]; meal.RecipeID == nil || *meal.RecipeID != w.other.ID {
		t.Errorf("unrelated meal = %+v, want it kept", meal)
	}
	if plan.Revision != w.plan.Revision+1 || len(plan.CookOrder) != 1 {
		t.Errorf("plan = revision %d, cook order %v; want %d, only the unrelated recipe", plan.Revision, plan.CookOrder, w.plan.Revision+1)
	}
	library, _ := w.recipes.ListRecipes(ctx)
	if len(library) != 1 || library[0].ID != w.other.ID {
		t.Errorf("library = %+v, want only the unrelated recipe", library)
	}
	if groups, _ := w.groups.ListVariantGroups(ctx); len(groups) != 0 {
		t.Errorf("groups = %+v, want none", groups)
	}
}

func TestAVariantGroupIsDeletedWithItsRecipesInOneTransaction(t *testing.T) {
	ctx := context.Background()
	w := newGroupedWeek(t)
	// The group's own row goes last, after its recipes and their meals.
	exec(t, w.db, `CREATE TRIGGER refuse_group_deletion BEFORE DELETE ON mealprep_variant_groups
		BEGIN SELECT RAISE(ABORT, 'refused'); END`)

	if err := w.groups.DeleteVariantGroup(ctx, w.group.ID, app.DeleteRecipes); err == nil {
		t.Fatal("DeleteVariantGroup succeeded, want the refusal")
	}

	plan, err := w.plans.GetPlan(ctx, w.plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Revision != w.plan.Revision {
		t.Errorf("plan revision = %d, want it unchanged at %d", plan.Revision, w.plan.Revision)
	}
	if meal := plan.Days[0].Meals[0]; meal.RecipeID == nil || *meal.RecipeID != w.banana.ID {
		t.Errorf("meal = %+v, want it still using the banana variant", meal)
	}
	for _, recipe := range []app.RecipeDocument{w.banana, w.apple} {
		got, err := w.recipes.Recipe(ctx, recipe.ID)
		if err != nil || got.VariantGroup == nil {
			t.Errorf("%s = %+v, %v; want it kept in its group", recipe.Name, got.VariantGroup, err)
		}
	}
}
