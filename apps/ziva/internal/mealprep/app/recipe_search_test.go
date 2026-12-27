package app_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

func TestSearchFindsRecipesWhoseNameHasEveryWordInNameOrder(t *testing.T) {
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	for _, name := range []string{"Żurek", "Chili con carne", "Zupa ogórkowa", "Carrot cake", "Lentil soup"} {
		draft := lentilSoup()
		draft.Name = name
		if _, err := recipes.Create(context.Background(), "", draft); err != nil {
			t.Fatal(err)
		}
	}

	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"car", []string{"Carrot cake", "Chili con carne"}},
		{"ZU", []string{"Zupa ogórkowa", "Żurek"}},
		{"zupa ogor", []string{"Zupa ogórkowa"}},
		{"con chili", []string{"Chili con carne"}},
		{"arne", []string{}},
		{"  ", []string{"Carrot cake", "Chili con carne", "Lentil soup", "Zupa ogórkowa", "Żurek"}},
	} {
		found, err := recipes.Search(context.Background(), tt.query)
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, hit := range found {
			names = append(names, hit.Name)
		}
		if !reflect.DeepEqual(names, tt.want) {
			t.Errorf("Search(%q) = %v, want %v", tt.query, names, tt.want)
		}
	}
}

// Search finds a recipe by its variant group's name too, with the same rule,
// and says whether the recipe's own name matched, which decides whether a
// picker opens its group with it highlighted.
func TestSearchFindsRecipesByTheirVariantGroupsNameAndSaysWhichMatchedByTheirOwn(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	groups := newVariantGroups(store)
	recipes := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	owsianka, _ := groups.Create(ctx, "Owsianka")
	for _, recipe := range []struct {
		name  string
		group bool
	}{{"Owsianka z bananem", true}, {"Skyr z jabłkiem", true}, {"Banana bread", false}, {"Zupa ogórkowa", false}} {
		draft := lentilSoup()
		draft.Name = recipe.name
		if recipe.group {
			draft.VariantGroup = groupID(owsianka.ID)
		}
		if _, err := recipes.Create(ctx, "", draft); err != nil {
			t.Fatal(err)
		}
	}

	for _, tt := range []struct {
		query string
		want  map[string]bool
	}{
		{"owsi", map[string]bool{"Owsianka z bananem": true, "Skyr z jabłkiem": false}},
		{"OWS jabl", map[string]bool{}},
		{"bana", map[string]bool{"Owsianka z bananem": true, "Banana bread": true}},
		{"", map[string]bool{"Banana bread": false, "Owsianka z bananem": false, "Skyr z jabłkiem": false, "Zupa ogórkowa": false}},
	} {
		found, err := recipes.Search(ctx, tt.query)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, hit := range found {
			got[hit.Name] = hit.OwnName
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Search(%q) = %v, want %v (name: own name matched)", tt.query, got, tt.want)
		}
	}
}
