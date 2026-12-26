package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

func TestDeletingAFoodSaysHowManyRecipesUseItAndADryRunKeepsIt(t *testing.T) {
	foods, db := serveFoodsOver(t)
	if created := foods.Post("/foods", oatsDraft); created.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", created.Code, created.Body)
	}
	recipes := store.NewRecipes(db)
	for _, name := range []string{"Porridge", "Granola"} {
		if _, err := recipes.CreateRecipe(context.Background(), domain.Recipe{
			Name: name, Servings: 1, Tags: []string{},
			Ingredients: []domain.Ingredient{{Amount: 50, Unit: "g", Name: "oats", Food: &domain.Food{ID: 1}}},
		}); err != nil {
			t.Fatal(err)
		}
	}

	dryRun := foods.Delete("/foods/1?dryRun=true")
	if want := `{"deleted":false,"recipes":2}` + "\n"; dryRun.Code != http.StatusOK || dryRun.Body.String() != want {
		t.Errorf("dry run = %d %s, want %s", dryRun.Code, dryRun.Body, want)
	}
	if read := foods.Get("/foods/1"); read.Code != http.StatusOK {
		t.Errorf("read after dry run status = %d, want 200", read.Code)
	}

	deleted := foods.Delete("/foods/1")
	if want := `{"deleted":true,"recipes":2}` + "\n"; deleted.Code != http.StatusOK || deleted.Body.String() != want {
		t.Errorf("delete = %d %s, want %s", deleted.Code, deleted.Body, want)
	}
}
