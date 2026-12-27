package api_test

import (
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/danielgtaylor/huma/v2/humatest"
)

func TestListRecipeGroceries(t *testing.T) {
	_, a := humatest.New(t)
	source := &fakeRecipeStore{summaries: []app.RecipeSummary{
		{ID: 2, Name: "Toast", Servings: 1, Tags: []string{}},
		{ID: 1, Name: "Chili", Servings: 4, Tags: []string{"dinner"}, Ingredients: []domain.Ingredient{{Name: "Beans", Amount: 1, Unit: "kg"}}},
	}}
	recipes := app.NewRecipes(source, nil, nil, nil, nil, strings.Compare)
	api.Register(a, nil, recipes, nil)
	got := a.Get("/recipe-groceries")
	want := `[{"id":1,"name":"Chili","servings":4,"tags":["dinner"],"items":[{"name":"beans","amount":1000,"unit":"g"}]},{"id":2,"name":"Toast","servings":1,"tags":[],"items":[]}]`
	if got.Code != 200 || strings.TrimSpace(got.Body.String()) != want {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
}
