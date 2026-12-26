package command_test

import (
	"net/http"
	"reflect"
	"testing"
)

type intakeRecipe struct {
	ID     int64              `json:"id"`
	Name   string             `json:"name"`
	Macros map[string]float64 `json:"macros"`
	// VariantGroup is nil for a recipe that stands alone.
	VariantGroup *struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"variantGroup"`
	OwnName bool `json:"ownName"`
}

// Intake copies a recipe's effective macros per serving, the ones meal prep
// shows: its override, else what its linked ingredients count to, else none.
func TestIntakeReadsRecipesWithTheirEffectiveMacros(t *testing.T) {
	w := newWired(t)
	var oats struct {
		ID int64 `json:"id"`
	}
	w.json(http.MethodPost, "/foods", map[string]any{
		"name": "Płatki owsiane", "basis": "g",
		"macros": map[string]any{"calories": 380, "protein": 13, "carbs": 60, "fat": 7},
	}, &oats)
	w.json(http.MethodPost, "/recipes", map[string]any{
		"name": "Owsianka", "servings": 2,
		"ingredients": []map[string]any{{"amount": 100, "unit": "g", "name": "płatki", "foodId": oats.ID}, {"amount": 1, "name": "salt"}},
	}, nil)
	w.json(http.MethodPost, "/recipes", map[string]any{
		"name": "Chili", "servings": 4,
		"macroOverride": map[string]any{"calories": 500, "protein": 30, "carbs": 40, "fat": 20},
	}, nil)
	w.json(http.MethodPost, "/recipes", map[string]any{"name": "Zupa ogórkowa", "servings": 4}, nil)

	var found struct {
		Recipes []intakeRecipe `json:"recipes"`
	}
	w.json(http.MethodGet, "/intake-recipes", nil, &found)
	want := []intakeRecipe{
		{ID: 2, Name: "Chili", Macros: map[string]float64{"calories": 500, "protein": 30, "carbs": 40, "fat": 20}},
		{ID: 1, Name: "Owsianka", Macros: map[string]float64{"calories": 190, "protein": 6.5, "carbs": 30, "fat": 3.5}},
		{ID: 3, Name: "Zupa ogórkowa"},
	}
	if !reflect.DeepEqual(found.Recipes, want) {
		t.Errorf("recipes = %+v, want %+v", found.Recipes, want)
	}

	// Search ignores case and diacritics, word by word, as food search does.
	w.json(http.MethodGet, "/intake-recipes?q=OGORK", nil, &found)
	if len(found.Recipes) != 1 || found.Recipes[0].Name != "Zupa ogórkowa" {
		t.Errorf("search for ogork = %+v, want the soup", found.Recipes)
	}

	var day struct {
		Totals map[string]float64 `json:"totals"`
	}
	w.json(http.MethodPost, "/intake-days/2026-12-05/recipe-entries", map[string]any{"mealTypeId": 1, "recipeId": 1, "servings": 2}, &day)
	if day.Totals["calories"] != 380 {
		t.Errorf("2 servings of owsianka = %v kcal, want 380", day.Totals)
	}
}

// Intake's recipe search is meal prep's: it finds recipes by their variant
// group's name too, and each found recipe carries its group and whether its
// own name matched. The entry still copies only the recipe.
func TestIntakeFindsRecipesWithTheirVariantGroup(t *testing.T) {
	w := newWired(t)
	var group struct {
		ID int64 `json:"id"`
	}
	w.json(http.MethodPost, "/variant-groups", map[string]any{"name": "Owsianka"}, &group)
	w.json(http.MethodPost, "/recipes", map[string]any{
		"name": "Skyr z bananem", "servings": 1, "variantGroupId": group.ID,
		"macroOverride": map[string]any{"calories": 400, "protein": 30, "carbs": 50, "fat": 8},
	}, nil)
	w.json(http.MethodPost, "/recipes", map[string]any{"name": "Banana bread", "servings": 8}, nil)

	var found struct {
		Recipes []intakeRecipe `json:"recipes"`
	}
	w.json(http.MethodGet, "/intake-recipes?q=owsianka", nil, &found)
	if len(found.Recipes) != 1 {
		t.Fatalf("search for owsianka = %+v, want the variant", found.Recipes)
	}
	variant := found.Recipes[0]
	if variant.Name != "Skyr z bananem" || variant.VariantGroup == nil || variant.VariantGroup.ID != group.ID || variant.VariantGroup.Name != "Owsianka" || variant.OwnName {
		t.Errorf("found by its group's name = %+v, want Skyr z bananem in Owsianka, not by its own name", variant)
	}

	found.Recipes = nil
	w.json(http.MethodGet, "/intake-recipes?q=banan", nil, &found)
	if len(found.Recipes) != 2 || !found.Recipes[0].OwnName || found.Recipes[0].VariantGroup != nil || !found.Recipes[1].OwnName || found.Recipes[1].VariantGroup == nil {
		t.Errorf("search for banan = %+v, want Banana bread alone and Skyr z bananem in its group, both by their own names", found.Recipes)
	}

	var day struct {
		MealTypes []struct {
			Entries []map[string]any `json:"entries"`
		} `json:"mealTypes"`
	}
	w.json(http.MethodPost, "/intake-days/2026-12-05/recipe-entries", map[string]any{"mealTypeId": 1, "recipeId": variant.ID, "servings": 1}, &day)
	entries := day.MealTypes[0].Entries
	if len(entries) != 1 || entries[0]["name"] != "Skyr z bananem" || entries[0]["macros"].(map[string]any)["calories"] != 400.0 {
		t.Errorf("entries = %+v, want a copy of Skyr z bananem", entries)
	}
}
