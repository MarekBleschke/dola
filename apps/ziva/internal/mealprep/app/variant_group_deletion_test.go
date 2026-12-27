package app_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestDeletingAVariantGroupAndUngroupingLeavesItsRecipesStandingAlone(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	recipes := newRecipes(store)
	owsianka, _ := groups.Create(ctx, "Owsianka")
	banana := createIn(t, recipes, "Owsianka z bananem", owsianka.ID)
	apple := createIn(t, recipes, "Owsianka z jabłkiem", owsianka.ID)

	if err := groups.Delete(ctx, owsianka.ID, app.UngroupRecipes); err != nil {
		t.Fatal(err)
	}

	for _, id := range []domain.RecipeID{banana.ID, apple.ID} {
		got, err := recipes.Get(ctx, id)
		if err != nil {
			t.Fatalf("recipe %d after ungrouping: %v", id, err)
		}
		if got.VariantGroup != nil {
			t.Errorf("%s group = %+v, want none", got.Name, got.VariantGroup)
		}
	}
	if got := groupNames(t, groups); len(got) != 0 {
		t.Errorf("groups = %q, want none", got)
	}
}

func TestDeletingAVariantGroupWithItsRecipesTurnsTheirMealsIntoPlaceholdersKeepingTheirNames(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	recipes := newRecipes(store)
	owsianka, _ := groups.Create(ctx, "Owsianka")
	banana := createIn(t, recipes, "Owsianka z bananem", owsianka.ID)
	apple := createIn(t, recipes, "Owsianka z jabłkiem", owsianka.ID)
	other, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	store.plans = newFakePlanStore(app.Plan{ID: 9, Revision: 2, Name: "Week", UpdatedAt: noon, Days: []app.PlanDay{{Label: "Monday", Meals: []app.PlanMeal{
		{MealTypeID: 1, RecipeID: &banana.ID, Servings: 1},
		{MealTypeID: 2, RecipeID: &apple.ID, Servings: 2},
		{MealTypeID: 3, RecipeID: &other.ID, Servings: 1},
	}}}})

	if err := groups.Delete(ctx, owsianka.ID, app.DeleteRecipes); err != nil {
		t.Fatal(err)
	}

	meals := store.plans.plans[9].Days[0].Meals
	for i, want := range []string{"Owsianka z bananem", "Owsianka z jabłkiem"} {
		if meals[i].RecipeID != nil || meals[i].PlaceholderName != want {
			t.Errorf("meal %d = %+v, want a placeholder named %q", i, meals[i], want)
		}
	}
	if meals[2].RecipeID == nil || *meals[2].RecipeID != other.ID {
		t.Errorf("unrelated meal = %+v, want it kept", meals[2])
	}
	library, _ := recipes.List(ctx)
	if len(library) != 1 || library[0].ID != other.ID {
		t.Errorf("library = %+v, want only %s", library, other.Name)
	}
	if got := groupNames(t, groups); len(got) != 0 {
		t.Errorf("groups = %q, want none", got)
	}
}

func TestTheDeletionPreviewCountsThePlanMealsThatWouldBecomePlaceholders(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	recipes := newRecipes(store)
	owsianka, _ := groups.Create(ctx, "Owsianka")
	banana := createIn(t, recipes, "Owsianka z bananem", owsianka.ID)
	createIn(t, recipes, "Owsianka z jabłkiem", owsianka.ID)
	other, _ := recipes.Create(ctx, "", lentilSoup())
	store.plans = newFakePlanStore(
		app.Plan{ID: 1, Days: []app.PlanDay{{Meals: []app.PlanMeal{{RecipeID: &banana.ID}, {RecipeID: &other.ID}}}, {Meals: []app.PlanMeal{{RecipeID: &banana.ID}}}}},
		app.Plan{ID: 2, Days: []app.PlanDay{{Meals: []app.PlanMeal{{RecipeID: &banana.ID}, {PlaceholderName: "Toast"}}}}},
	)

	got, err := groups.DeletionPreview(ctx, owsianka.ID)

	if err != nil {
		t.Fatal(err)
	}
	if want := (app.VariantGroupDeletion{RecipeCount: 2, PlaceholderMealCount: 3}); got != want {
		t.Errorf("preview = %+v, want %+v", got, want)
	}
	if _, err := groups.DeletionPreview(ctx, 404); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("previewing an unknown group = %v, want ErrVariantGroupNotFound", err)
	}
}

func TestAnEmptyVariantGroupIsDeletedWithoutChoosingWhatBecomesOfItsRecipes(t *testing.T) {
	ctx := context.Background()
	groups := newVariantGroups(newFakeRecipeStore())
	empty, _ := groups.Create(ctx, "Owsianka")

	if err := groups.Delete(ctx, empty.ID, app.NoDeletionMode); err != nil {
		t.Fatal(err)
	}

	if got := groupNames(t, groups); len(got) != 0 {
		t.Errorf("groups = %q, want none", got)
	}
}

func TestAVariantGroupWithRecipesIsDeletedOnlyOnceTheirFateIsChosen(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	owsianka, _ := groups.Create(ctx, "Owsianka")
	banana := createIn(t, newRecipes(store), "Owsianka z bananem", owsianka.ID)

	for _, mode := range []app.GroupDeletionMode{app.NoDeletionMode, "archive"} {
		if err := groups.Delete(ctx, owsianka.ID, mode); !errors.Is(err, app.ErrVariantGroupDeletionMode) {
			t.Errorf("Delete with mode %q = %v, want ErrVariantGroupDeletionMode", mode, err)
		}
	}
	if got, _ := newRecipes(store).Get(ctx, banana.ID); got.VariantGroup == nil {
		t.Errorf("recipe left its group: %+v", got)
	}
	if err := groups.Delete(ctx, 404, app.UngroupRecipes); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("deleting an unknown group = %v, want ErrVariantGroupNotFound", err)
	}
}

func newRecipes(store *fakeRecipeStore) *app.Recipes {
	return app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
}

// createIn saves a recipe named name in the variant group.
func createIn(t *testing.T, recipes *app.Recipes, name string, group domain.VariantGroupID) app.RecipeDocument {
	t.Helper()
	draft := lentilSoup()
	draft.Name = name
	draft.VariantGroup = groupID(group)
	created, err := recipes.Create(context.Background(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func (f *fakeRecipeStore) VariantGroupDeletion(_ context.Context, id domain.VariantGroupID) (app.VariantGroupDeletion, error) {
	if _, ok := f.groups[id]; !ok {
		return app.VariantGroupDeletion{}, app.ErrVariantGroupNotFound
	}
	deletion := app.VariantGroupDeletion{}
	for _, recipe := range f.members(id) {
		deletion.RecipeCount++
		if f.plans == nil {
			continue
		}
		for _, plan := range f.plans.plans {
			for _, day := range plan.Days {
				for _, meal := range day.Meals {
					if meal.RecipeID != nil && *meal.RecipeID == recipe {
						deletion.PlaceholderMealCount++
					}
				}
			}
		}
	}
	return deletion, nil
}

func (f *fakeRecipeStore) DeleteVariantGroup(ctx context.Context, id domain.VariantGroupID, mode app.GroupDeletionMode) error {
	if _, ok := f.groups[id]; !ok {
		return app.ErrVariantGroupNotFound
	}
	for _, recipe := range f.members(id) {
		if mode == app.DeleteRecipes {
			if err := f.DeleteRecipe(ctx, recipe); err != nil {
				return err
			}
			continue
		}
		document := f.documents[recipe]
		document.VariantGroup = nil
		document.Revision++
		f.documents[recipe] = document
	}
	delete(f.groups, id)
	return nil
}

// members returns the ids of the group's recipes.
func (f *fakeRecipeStore) members(id domain.VariantGroupID) []domain.RecipeID {
	members := []domain.RecipeID{}
	for _, recipe := range slices.Sorted(maps.Keys(f.documents)) {
		if group := f.documents[recipe].VariantGroup; group != nil && group.ID == id {
			members = append(members, recipe)
		}
	}
	return members
}
