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

// The fake recipe store keeps the variant groups too, as the real store keeps
// both in one database: a recipe's group is read with the recipe.

func (f *fakeRecipeStore) ListVariantGroups(context.Context) ([]domain.VariantGroup, error) {
	if f.err != nil {
		return nil, f.err
	}
	groups := []domain.VariantGroup{}
	for _, id := range slices.Backward(slices.Sorted(maps.Keys(f.groups))) {
		groups = append(groups, domain.VariantGroup{ID: id, Name: f.groups[id]})
	}
	return groups, nil
}

func (f *fakeRecipeStore) CreateVariantGroup(_ context.Context, name string) (domain.VariantGroup, error) {
	if f.err != nil {
		return domain.VariantGroup{}, f.err
	}
	id := domain.VariantGroupID(len(f.groups) + 50)
	f.groups[id] = name
	return domain.VariantGroup{ID: id, Name: name}, nil
}

func (f *fakeRecipeStore) RenameVariantGroup(_ context.Context, id domain.VariantGroupID, name string) error {
	if f.err != nil {
		return f.err
	}
	if _, ok := f.groups[id]; !ok {
		return app.ErrVariantGroupNotFound
	}
	f.groups[id] = name
	return nil
}

func newVariantGroups(store *fakeRecipeStore) *app.VariantGroups {
	return app.NewVariantGroups(store, strings.Compare)
}

func groupNames(t *testing.T, groups *app.VariantGroups) []string {
	t.Helper()
	list, err := groups.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, group := range list {
		names = append(names, group.Name)
	}
	return names
}

func TestACreatedVariantGroupIsListedByNameEvenWithNoRecipes(t *testing.T) {
	ctx := context.Background()
	groups := newVariantGroups(newFakeRecipeStore())

	created, err := groups.Create(ctx, "  Owsianka ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := groups.Create(ctx, "Huel shake"); err != nil {
		t.Fatal(err)
	}

	if created.Name != "Owsianka" {
		t.Errorf("created name = %q, want it trimmed", created.Name)
	}
	if got, want := groupNames(t, groups), []string{"Huel shake", "Owsianka"}; !slices.Equal(got, want) {
		t.Errorf("groups = %q, want %q", got, want)
	}
}

func TestAVariantGroupNeedsAName(t *testing.T) {
	groups := newVariantGroups(newFakeRecipeStore())

	_, err := groups.Create(context.Background(), "   ")

	if !errors.Is(err, app.ErrVariantGroupNameEmpty) {
		t.Fatalf("Create = %v, want ErrVariantGroupNameEmpty", err)
	}
	if got := groupNames(t, groups); len(got) != 0 {
		t.Errorf("groups = %q, want none", got)
	}
}

func TestVariantGroupNamesAreUniqueIgnoringCase(t *testing.T) {
	ctx := context.Background()
	groups := newVariantGroups(newFakeRecipeStore())
	if _, err := groups.Create(ctx, "Łosoś z ryżem"); err != nil {
		t.Fatal(err)
	}

	_, err := groups.Create(ctx, " łOSOŚ Z RYŻEM")

	if !errors.Is(err, app.ErrVariantGroupNameTaken) {
		t.Fatalf("Create = %v, want ErrVariantGroupNameTaken", err)
	}
}

func TestRenamingAVariantGroupChangesOnlyItsName(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	owsianka, err := groups.Create(ctx, "Owsianka")
	if err != nil {
		t.Fatal(err)
	}
	huel, err := groups.Create(ctx, "Huel")
	if err != nil {
		t.Fatal(err)
	}

	renamed, err := groups.Rename(ctx, owsianka.ID, " OWSIANKA ")
	if err != nil {
		t.Fatalf("renaming to its own name in other case: %v", err)
	}
	if renamed != (domain.VariantGroup{ID: owsianka.ID, Name: "OWSIANKA"}) {
		t.Errorf("renamed = %+v", renamed)
	}
	if _, err := groups.Rename(ctx, huel.ID, "owsianka"); !errors.Is(err, app.ErrVariantGroupNameTaken) {
		t.Errorf("renaming to another group's name = %v, want ErrVariantGroupNameTaken", err)
	}
	if _, err := groups.Rename(ctx, huel.ID, ""); !errors.Is(err, app.ErrVariantGroupNameEmpty) {
		t.Errorf("renaming to a blank name = %v, want ErrVariantGroupNameEmpty", err)
	}
	if _, err := groups.Rename(ctx, 404, "Pasta"); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("renaming an unknown group = %v, want ErrVariantGroupNotFound", err)
	}
	if got, want := groupNames(t, groups), []string{"Huel", "OWSIANKA"}; !slices.Equal(got, want) {
		t.Errorf("groups = %q, want %q", got, want)
	}
}

func groupID(id domain.VariantGroupID) *domain.VariantGroupID { return &id }

func TestARecipeJoinsMovesBetweenAndLeavesVariantGroupsThroughItsDocument(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	recipes := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	owsianka, _ := groups.Create(ctx, "Owsianka")
	huel, _ := groups.Create(ctx, "Huel")

	draft := lentilSoup()
	draft.Name = "Owsianka z bananem"
	draft.VariantGroup = groupID(owsianka.ID)
	created, err := recipes.Create(ctx, "", draft)
	if err != nil {
		t.Fatal(err)
	}
	if created.VariantGroup == nil || *created.VariantGroup != owsianka {
		t.Fatalf("created group = %+v, want %+v", created.VariantGroup, owsianka)
	}

	draft.VariantGroup = groupID(huel.ID)
	moved, err := recipes.Update(ctx, created.ID, created.Revision, draft)
	if err != nil {
		t.Fatal(err)
	}
	if moved.VariantGroup == nil || *moved.VariantGroup != huel {
		t.Fatalf("moved group = %+v, want %+v", moved.VariantGroup, huel)
	}
	library, _ := recipes.List(ctx)
	if got := library[0].VariantGroup; got == nil || *got != huel {
		t.Errorf("summary group = %+v, want %+v", got, huel)
	}

	draft.VariantGroup = nil
	left, err := recipes.Update(ctx, created.ID, moved.Revision, draft)
	if err != nil {
		t.Fatal(err)
	}
	if left.VariantGroup != nil {
		t.Errorf("group after leaving = %+v, want none", left.VariantGroup)
	}
	if got, want := groupNames(t, groups), []string{"Huel", "Owsianka"}; !slices.Equal(got, want) {
		t.Errorf("groups = %q, want both kept, empty", got)
	}
}

func TestARecipeCannotJoinAVariantGroupThatIsGone(t *testing.T) {
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	draft := lentilSoup()
	draft.VariantGroup = groupID(404)

	_, err := recipes.Create(context.Background(), "", draft)

	if got := locations(problems(t, err)); !slices.Equal(got, []string{"variantGroupId"}) {
		t.Errorf("problems at %q, want variantGroupId", got)
	}
}

func TestRenamingAVariantGroupLeavesItsRecipesNamesAlone(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	recipes := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	group, _ := groups.Create(ctx, "Owsianka")
	draft := lentilSoup()
	draft.VariantGroup = groupID(group.ID)
	created, err := recipes.Create(ctx, "", draft)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := groups.Rename(ctx, group.ID, "Porridge"); err != nil {
		t.Fatal(err)
	}

	got, _ := recipes.Get(ctx, created.ID)
	if got.Name != "Lentil soup" || got.VariantGroup == nil || got.VariantGroup.Name != "Porridge" {
		t.Errorf("recipe = %q in %+v, want Lentil soup in Porridge", got.Name, got.VariantGroup)
	}
}

func TestAddingARecipeToAVariantGroupMovesItFromAnotherAndKeepsTheRestOfTheRecipe(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	recipes := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	owsianka, _ := groups.Create(ctx, "Owsianka")
	huel, _ := groups.Create(ctx, "Huel")
	draft := lentilSoup()
	draft.VariantGroup = groupID(owsianka.ID)
	created, _ := recipes.Create(ctx, "", draft)

	moved, err := recipes.SetVariantGroup(ctx, created.ID, groupID(huel.ID))
	if err != nil {
		t.Fatal(err)
	}
	if moved.VariantGroup == nil || *moved.VariantGroup != huel {
		t.Errorf("group after moving = %+v, want %+v", moved.VariantGroup, huel)
	}
	if moved.Name != created.Name || len(moved.Ingredients) != len(created.Ingredients) {
		t.Errorf("recipe changed besides its group: %+v", moved.Recipe)
	}
}

func TestRemovingTheLastRecipeFromAVariantGroupLeavesTheGroupEmptyAndTheRecipeInTheLibrary(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	recipes := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	owsianka, _ := groups.Create(ctx, "Owsianka")
	draft := lentilSoup()
	draft.VariantGroup = groupID(owsianka.ID)
	created, _ := recipes.Create(ctx, "", draft)

	left, err := recipes.SetVariantGroup(ctx, created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if left.VariantGroup != nil {
		t.Errorf("group after leaving = %+v, want none", left.VariantGroup)
	}
	library, _ := recipes.List(ctx)
	if len(library) != 1 || library[0].VariantGroup != nil {
		t.Errorf("library = %+v, want the stand-alone recipe", library)
	}
	if got, want := groupNames(t, groups), []string{"Owsianka"}; !slices.Equal(got, want) {
		t.Errorf("groups = %q, want the empty group kept", got)
	}
}

func TestSettingTheGroupOfAMissingRecipeOrIntoAMissingGroupIsRefused(t *testing.T) {
	ctx := context.Background()
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	if _, err := recipes.SetVariantGroup(ctx, 404, nil); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Errorf("missing recipe: err = %v, want ErrRecipeNotFound", err)
	}
	created, _ := recipes.Create(ctx, "", lentilSoup())
	if _, err := recipes.SetVariantGroup(ctx, created.ID, groupID(404)); !errors.Is(err, app.ErrVariantGroupNotFound) {
		t.Errorf("missing group: err = %v, want ErrVariantGroupNotFound", err)
	}
}
