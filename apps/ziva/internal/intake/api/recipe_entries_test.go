package api_test

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

// fakeRecipes stands in for meal prep's recipes, in name order. A query
// matches a name that contains it.
type fakeRecipes struct {
	recipes []domain.Recipe
}

func (f *fakeRecipes) FindRecipes(_ context.Context, query string) ([]app.FoundRecipe, error) {
	found := []app.FoundRecipe{}
	for _, recipe := range f.recipes {
		if strings.Contains(strings.ToLower(recipe.Name), strings.ToLower(query)) {
			found = append(found, app.FoundRecipe{Recipe: recipe, OwnName: query != ""})
		}
	}
	return found, nil
}

func (f *fakeRecipes) Recipe(_ context.Context, id domain.RecipeID) (domain.Recipe, error) {
	for _, recipe := range f.recipes {
		if recipe.ID == id {
			return recipe, nil
		}
	}
	return domain.Recipe{}, app.ErrRecipeNotFound
}

func macrosOf(calories, protein, carbs, fat float64) *domain.Macros {
	return &domain.Macros{Calories: calories, Protein: protein, Carbs: carbs, Fat: fat}
}

// serveDaysWithRecipes serves intake over a fresh database, reading recipes
// from recipes: Chili (12, 500 kcal a serving) and Grandma's soup (13,
// unknown macros).
func serveDaysWithRecipes(t *testing.T) (humatest.TestAPI, *fakeRecipes) {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	recipes := &fakeRecipes{recipes: []domain.Recipe{
		{ID: 12, Name: "Chili", Macros: macrosOf(500, 30, 40, 20)},
		{ID: 13, Name: "Grandma's soup"},
	}}
	_, testAPI := humatest.New(t)
	days := app.NewDays(store.NewMealTypes(db), store.NewEntries(db), store.NewGoals(db), store.NewFoods(db), fakeFoodResolver{}, recipes, noKeys)
	api.Register(testAPI, days, app.NewGoals(store.NewGoals(db)))
	return testAPI, recipes
}

func TestRecipesAreFoundWithTheirMacrosPerServing(t *testing.T) {
	days, _ := serveDaysWithRecipes(t)

	got := days.Get("/intake-recipes?q=s")

	want := `{"recipes":[{"id":13,"name":"Grandma's soup","ownName":true}]}` + "\n"
	if got.Code != http.StatusOK || got.Body.String() != want {
		t.Errorf("search = %d %s, want %s", got.Code, got.Body, want)
	}
	all := days.Get("/intake-recipes")
	if !strings.Contains(all.Body.String(), `{"id":12,"name":"Chili","macros":{"calories":500,"protein":30,"carbs":40,"fat":20},"ownName":false}`) {
		t.Errorf("all recipes = %s, want Chili with its macros", all.Body)
	}
}

const chiliEntry = `{"id":1,"mealTypeId":2,"kind":"recipe","name":"Chili",` +
	`"recipe":{"recipeId":12,"perServing":{"calories":500,"protein":30,"carbs":40,"fat":20},"servings":1.5},` +
	`"macros":{"calories":750,"protein":45,"carbs":60,"fat":30}}`

func TestARecipeEntryIsAddedAsACopyOfTheRecipe(t *testing.T) {
	days, recipes := serveDaysWithRecipes(t)

	added := days.Post("/intake-days/2026-12-05/recipe-entries", map[string]any{"mealTypeId": 2, "recipeId": 12, "servings": 1.5})
	if added.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", added.Code, added.Body)
	}
	if !strings.Contains(added.Body.String(), chiliEntry) {
		t.Errorf("day = %s, want the entry %s", added.Body, chiliEntry)
	}

	// Editing and then deleting the recipe leaves the entry as it was.
	recipes.recipes[0] = domain.Recipe{ID: 12, Name: "Hot chili", Macros: macrosOf(900, 1, 1, 1)}
	if got := days.Get("/intake-days/2026-12-05"); !strings.Contains(got.Body.String(), chiliEntry) {
		t.Errorf("after editing the recipe, day = %s, want the entry unchanged", got.Body)
	}
	recipes.recipes = nil
	if got := days.Get("/intake-days/2026-12-05"); !strings.Contains(got.Body.String(), chiliEntry) {
		t.Errorf("after deleting the recipe, day = %s, want the entry unchanged", got.Body)
	}
}

func TestARecipeEntryChangesItsServingsFromItsCopy(t *testing.T) {
	days, recipes := serveDaysWithRecipes(t)
	days.Post("/intake-days/2026-12-05/recipe-entries", map[string]any{"mealTypeId": 2, "recipeId": 12, "servings": 1})
	recipes.recipes[0].Macros = macrosOf(900, 1, 1, 1)

	changed := days.Put("/intake-days/2026-12-05/recipe-entries/1", map[string]any{"servings": 0.5})
	if changed.Code != http.StatusOK {
		t.Fatalf("change = %d %s", changed.Code, changed.Body)
	}
	day := decodeDay(t, changed.Body.String())
	if want := map[string]float64{"calories": 250, "protein": 15, "carbs": 20, "fat": 10}; !equalTotals(day.Totals, want) {
		t.Errorf("totals = %v, want %v from the copied macros", day.Totals, want)
	}
	if got := days.Put("/intake-days/2026-12-05/recipe-entries/1", map[string]any{"servings": 0}); got.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(got.Body.String(), `"location":"servings"`) {
		t.Errorf("0 servings = %d %s, want 422 at servings", got.Code, got.Body)
	}
	days.Post("/intake-days/2026-12-05/entries", map[string]any{"mealTypeId": 1, "name": "Coffee", "calories": 30})
	if got := days.Put("/intake-days/2026-12-05/recipe-entries/2", map[string]any{"servings": 1}); got.Code != http.StatusNotFound {
		t.Errorf("servings of a calorie entry = %d %s, want 404", got.Code, got.Body)
	}
	if got := days.Put("/intake-days/2026-12-05/entries/1", map[string]any{"name": "Chili", "calories": 1}); got.Code != http.StatusNotFound {
		t.Errorf("calorie edit of a recipe entry = %d %s, want 404", got.Code, got.Body)
	}
}

func TestARecipeEntryNeedsARecipeAndServings(t *testing.T) {
	days, _ := serveDaysWithRecipes(t)

	refused := days.Post("/intake-days/2026-12-05/recipe-entries", map[string]any{"mealTypeId": 99, "recipeId": 42})
	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("add = %d %s, want 422", refused.Code, refused.Body)
	}
	for _, location := range []string{"recipeId", "servings", "mealTypeId"} {
		if !strings.Contains(refused.Body.String(), `"location":"`+location+`"`) {
			t.Errorf("problems = %s, want one at %s", refused.Body, location)
		}
	}
}

func TestAnUnknownRecipeEntryWarnsAddsNothingAndIsTypedByHand(t *testing.T) {
	days, _ := serveDaysWithRecipes(t)
	days.Post("/intake-days/2026-12-05/recipe-entries", map[string]any{"mealTypeId": 2, "recipeId": 12, "servings": 1})

	added := days.Post("/intake-days/2026-12-05/recipe-entries", map[string]any{"mealTypeId": 2, "recipeId": 13, "servings": 2})
	want := `{"id":2,"mealTypeId":2,"kind":"recipe","name":"Grandma's soup","recipe":{"recipeId":13,"servings":2},` +
		`"macros":{"calories":0,"protein":0,"carbs":0,"fat":0},` +
		`"warnings":[{"code":"unknown_macros","message":"Grandma's soup has unknown macros, so it adds nothing. Type its kcal by hand."}]}`
	if !strings.Contains(added.Body.String(), want) {
		t.Errorf("day = %s, want the entry %s", added.Body, want)
	}
	if got := decodeDay(t, added.Body.String()).Totals["calories"]; got != 500 {
		t.Errorf("totals = %v kcal, want 500 from the chili alone", got)
	}

	if got := days.Post("/intake-days/2026-12-05/recipe-entries/1/calorie-entry", map[string]any{"name": "Chili", "calories": 1}); got.Code != http.StatusNotFound {
		t.Errorf("typing a known recipe entry by hand = %d %s, want 404", got.Code, got.Body)
	}
	if got := days.Post("/intake-days/2026-12-05/recipe-entries/2/calorie-entry", map[string]any{"name": "Grandma's soup"}); got.Code != http.StatusUnprocessableEntity {
		t.Errorf("no kcal = %d %s, want 422", got.Code, got.Body)
	}
	typed := days.Post("/intake-days/2026-12-05/recipe-entries/2/calorie-entry", map[string]any{"name": "Grandma's soup", "calories": 420})
	if typed.Code != http.StatusOK {
		t.Fatalf("typed by hand = %d %s", typed.Code, typed.Body)
	}
	wantTyped := `{"id":2,"mealTypeId":2,"kind":"calorie","name":"Grandma's soup","calories":420,"macros":{"calories":420,"protein":0,"carbs":0,"fat":0}}`
	if !strings.Contains(typed.Body.String(), wantTyped) {
		t.Errorf("day = %s, want the entry %s", typed.Body, wantTyped)
	}
	if got := decodeDay(t, typed.Body.String()).Totals["calories"]; got != 920 {
		t.Errorf("totals = %v kcal, want 920", got)
	}
}
