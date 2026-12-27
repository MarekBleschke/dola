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

// groupedPorridge saves the porridge recipe in a variant group, with every
// kind of thing a duplicate has to copy.
func groupedPorridge(t *testing.T) (*app.Recipes, *fakeRecipeStore, app.RecipeDocument) {
	t.Helper()
	store := newFakeRecipeStore()
	store.groups[5] = "Owsianka"
	recipes := app.NewRecipes(store, knownFoods{rolledOats.ID: rolledOats}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	group := domain.VariantGroupID(5)
	draft := porridgeDraft(rolledOats.ID)
	draft.Tags = []string{"breakfast", "Meal prep"}
	draft.Description = "Cook the oats."
	draft.MacroOverride = &domain.Macros{Calories: 400, Protein: 20, Carbs: 50, Fat: 10}
	draft.VariantGroup = &group
	original, err := recipes.Create(context.Background(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	return recipes, store, original
}

func TestADuplicateVariantCopiesTheRecipeUnderTheNewNameInTheSameGroup(t *testing.T) {
	ctx := context.Background()
	recipes, _, original := groupedPorridge(t)

	copied, err := recipes.DuplicateAsVariant(ctx, "", original.ID, "  Porridge with banana ")
	if err != nil {
		t.Fatal(err)
	}

	if copied.ID == original.ID || copied.Name != "Porridge with banana" {
		t.Errorf("copy = #%d %q, want a new recipe named Porridge with banana", copied.ID, copied.Name)
	}
	if copied.VariantGroup == nil || copied.VariantGroup.ID != 5 || copied.VariantGroup.Name != "Owsianka" {
		t.Errorf("group = %+v, want the original's", copied.VariantGroup)
	}
	if copied.Servings != original.Servings || copied.Description != original.Description {
		t.Errorf("servings, description = %v, %q; want %v, %q", copied.Servings, copied.Description, original.Servings, original.Description)
	}
	if !reflect.DeepEqual(copied.Tags, original.Tags) {
		t.Errorf("tags = %v, want %v", copied.Tags, original.Tags)
	}
	if !reflect.DeepEqual(copied.MacroOverride, original.MacroOverride) {
		t.Errorf("macro override = %+v, want %+v", copied.MacroOverride, original.MacroOverride)
	}
	if !reflect.DeepEqual(copied.Ingredients, original.Ingredients) {
		t.Errorf("ingredients = %+v, want %+v", copied.Ingredients, original.Ingredients)
	}
	if copied.Ingredients[1].Food == nil || copied.Ingredients[0].Food != nil {
		t.Errorf("food links = %+v, %+v; want oats linked and salt unlinked", copied.Ingredients[1].Food, copied.Ingredients[0].Food)
	}
}

func TestDuplicatingAVariantLeavesTheOriginalAsItWas(t *testing.T) {
	ctx := context.Background()
	recipes, _, original := groupedPorridge(t)

	if _, err := recipes.DuplicateAsVariant(ctx, "", original.ID, "Porridge with banana"); err != nil {
		t.Fatal(err)
	}

	after, err := recipes.Get(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, original) {
		t.Errorf("original = %+v, want it unchanged: %+v", after, original)
	}
}

func TestADuplicateVariantNeedsAName(t *testing.T) {
	recipes, _, original := groupedPorridge(t)

	_, err := recipes.DuplicateAsVariant(context.Background(), "", original.ID, "   ")

	if got := problems(t, err); !reflect.DeepEqual(got, map[string]string{"name": "Enter a recipe name."}) {
		t.Errorf("problems = %v, want the name one", got)
	}
}

func TestOnlyARecipeInAGroupCanBeDuplicatedAsAVariant(t *testing.T) {
	ctx := context.Background()
	recipes, _, _ := groupedPorridge(t)
	alone, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := recipes.DuplicateAsVariant(ctx, "", alone.ID, "Soup 2"); !errors.Is(err, app.ErrRecipeNotInVariantGroup) {
		t.Errorf("error = %v, want ErrRecipeNotInVariantGroup", err)
	}
	if _, err := recipes.DuplicateAsVariant(ctx, "", 999, "Soup 2"); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Errorf("error = %v, want ErrRecipeNotFound", err)
	}
}
