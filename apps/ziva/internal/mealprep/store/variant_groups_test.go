package store_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

var _ app.VariantGroupStore = (*store.VariantGroups)(nil)

func TestVariantGroupsAreStoredAndRenamed(t *testing.T) {
	ctx := context.Background()
	groups := store.NewVariantGroups(open(t))

	owsianka, err := groups.CreateVariantGroup(ctx, "Owsianka")
	if err != nil {
		t.Fatal(err)
	}
	huel, err := groups.CreateVariantGroup(ctx, "Huel")
	if err != nil {
		t.Fatal(err)
	}
	if err := groups.RenameVariantGroup(ctx, huel.ID, "Huel shake"); err != nil {
		t.Fatal(err)
	}

	got, err := groups.ListVariantGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.VariantGroup{owsianka, {ID: huel.ID, Name: "Huel shake"}}
	slices.SortFunc(got, func(a, b domain.VariantGroup) int { return int(a.ID - b.ID) })
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %+v, want %+v", got, want)
	}
	if err := groups.RenameVariantGroup(ctx, 404, "Pasta"); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("renaming an unknown group = %v, want ErrVariantGroupNotFound", err)
	}
}

func TestTheDatabaseRefusesAVariantGroupNameTakenIgnoringCase(t *testing.T) {
	ctx := context.Background()
	groups := store.NewVariantGroups(open(t))
	if _, err := groups.CreateVariantGroup(ctx, "Owsianka"); err != nil {
		t.Fatal(err)
	}
	pasta, err := groups.CreateVariantGroup(ctx, "Pasta")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := groups.CreateVariantGroup(ctx, "OWSIANKA"); !errors.Is(err, app.ErrVariantGroupNameTaken) {
		t.Errorf("creating = %v, want ErrVariantGroupNameTaken", err)
	}
	if err := groups.RenameVariantGroup(ctx, pasta.ID, "owsianka"); !errors.Is(err, app.ErrVariantGroupNameTaken) {
		t.Errorf("renaming = %v, want ErrVariantGroupNameTaken", err)
	}
}

func TestARecipesVariantGroupIsSavedReadAndCleared(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	groups := store.NewVariantGroups(db)
	recipes := store.NewRecipes(db)
	owsianka, err := groups.CreateVariantGroup(ctx, "Owsianka")
	if err != nil {
		t.Fatal(err)
	}
	recipe := lentilSoup()
	recipe.VariantGroup = &domain.VariantGroup{ID: owsianka.ID}

	created, err := recipes.CreateRecipe(ctx, recipe)
	if err != nil {
		t.Fatal(err)
	}
	if created.VariantGroup == nil || *created.VariantGroup != owsianka {
		t.Errorf("created group = %+v, want %+v", created.VariantGroup, owsianka)
	}
	library, err := recipes.ListRecipes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := library[0].VariantGroup; got == nil || *got != owsianka {
		t.Errorf("summary group = %+v, want %+v", got, owsianka)
	}

	recipe = created.Recipe
	recipe.VariantGroup = nil
	cleared, err := recipes.UpdateRecipe(ctx, recipe, created.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.VariantGroup != nil {
		t.Errorf("group after clearing = %+v, want none", cleared.VariantGroup)
	}
	if list, _ := groups.ListVariantGroups(ctx); len(list) != 1 {
		t.Errorf("groups = %+v, want the empty group kept", list)
	}
}

func TestARecipeCannotBeSavedInAVariantGroupThatIsGone(t *testing.T) {
	ctx := context.Background()
	recipes := store.NewRecipes(open(t))
	recipe := lentilSoup()
	recipe.VariantGroup = &domain.VariantGroup{ID: 404}

	if _, err := recipes.CreateRecipe(ctx, recipe); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("creating = %v, want ErrVariantGroupNotFound", err)
	}
	created, err := recipes.CreateRecipe(ctx, lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	recipe.ID = created.ID
	if _, err := recipes.UpdateRecipe(ctx, recipe, created.Revision); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("updating = %v, want ErrVariantGroupNotFound", err)
	}
}
