package store_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

// porridgeWith is a recipe whose oats are linked to oats and whose salt isn't.
func porridgeWith(oats domain.Food) domain.Recipe {
	return domain.Recipe{
		Name:     "Porridge",
		Servings: 2,
		Tags:     []string{},
		Ingredients: []domain.Ingredient{
			{Amount: 100, Unit: "g", Name: "oats", Food: &domain.Food{ID: oats.ID}},
			{Amount: 1, Unit: "pinch", Name: "salt"},
		},
	}
}

func TestALinkedIngredientReadsBackWithItsWholeFood(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	oats, err := store.NewFoods(db).CreateFood(ctx, oatsFood())
	if err != nil {
		t.Fatal(err)
	}
	recipes := store.NewRecipes(db)
	created, err := recipes.CreateRecipe(ctx, porridgeWith(oats))
	if err != nil {
		t.Fatal(err)
	}

	got, err := recipes.Recipe(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.Ingredient{
		{Amount: 100, Unit: "g", Name: "oats", Food: &oats},
		{Amount: 1, Unit: "pinch", Name: "salt"},
	}
	if !reflect.DeepEqual(got.Ingredients, want) {
		t.Errorf("Ingredients = %+v, want %+v", got.Ingredients, want)
	}
}

func TestTheLibraryAndPlansSeeLinkedFoods(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	oats, err := store.NewFoods(db).CreateFood(ctx, oatsFood())
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.NewRecipes(db).CreateRecipe(ctx, porridgeWith(oats))
	if err != nil {
		t.Fatal(err)
	}

	summaries, err := store.NewRecipes(db).ListRecipes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, known := summaries[0].Macros(); !known || got != oats.Macros.Scale(0.5) {
		t.Errorf("summary macros = %+v, %v; want half of 100 g of oats", got, known)
	}
	recipes, err := store.NewPlans(db).RecipesByID(ctx, []domain.RecipeID{created.ID})
	if err != nil {
		t.Fatal(err)
	}
	if food := recipes[0].Ingredients[0].Food; food == nil || !reflect.DeepEqual(*food, oats) {
		t.Errorf("plan recipe's oats link to %+v, want %+v", food, oats)
	}
}

// Deleting a food leaves its ingredients in place, by name, unlinked.
func TestDeletingAFoodUnlinksItsIngredients(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	foods := store.NewFoods(db)
	oats, err := foods.CreateFood(ctx, oatsFood())
	if err != nil {
		t.Fatal(err)
	}
	recipes := store.NewRecipes(db)
	created, err := recipes.CreateRecipe(ctx, porridgeWith(oats))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := recipes.CreateRecipe(ctx, porridgeWith(oats)); err != nil {
		t.Fatal(err)
	}
	if _, err := recipes.CreateRecipe(ctx, domain.Recipe{Name: "Salted water", Servings: 1, Tags: []string{},
		Ingredients: []domain.Ingredient{{Amount: 1, Unit: "pinch", Name: "salt"}}}); err != nil {
		t.Fatal(err)
	}

	using, err := foods.RecipesUsingFood(ctx, oats.ID)
	if err != nil || using != 2 {
		t.Errorf("RecipesUsingFood() = %d, %v; want 2", using, err)
	}
	unlinked, err := foods.DeleteFood(ctx, oats.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unlinked != 2 {
		t.Errorf("DeleteFood() unlinked %d recipes, want 2", unlinked)
	}

	got, err := recipes.Recipe(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Ingredients) != 2 || got.Ingredients[0].Name != "oats" || got.Ingredients[0].Food != nil {
		t.Errorf("Ingredients = %+v, want unlinked oats and salt", got.Ingredients)
	}
	if got.Revision != created.Revision {
		t.Errorf("Revision = %d, want %d unchanged", got.Revision, created.Revision)
	}
}
