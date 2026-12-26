package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type recentBody struct {
	Entries []struct {
		ID   int64  `json:"id"`
		Kind string `json:"kind"`
		Name string `json:"name"`
	} `json:"entries"`
}

func recentOf(t *testing.T, body string) recentBody {
	t.Helper()
	var got recentBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("recent = %s: %v", body, err)
	}
	return got
}

func (r recentBody) names() []string {
	names := []string{}
	for _, entry := range r.Entries {
		names = append(names, entry.Name)
	}
	return names
}

func TestRecentlyUsedListsWhatWasAddedInThatMealTypeNewestFirstWithoutDuplicates(t *testing.T) {
	days, _ := serveDaysWithRecipes(t)
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": "Coffee", "calories": 30})
	days.Post("/intake-days/2026-12-01/recipe-entries", map[string]any{"mealTypeId": 1, "recipeId": 12, "servings": 1.5})
	days.Post("/intake-days/2026-12-02/entries", map[string]any{"mealTypeId": 2, "name": "Toast", "calories": 200})
	days.Post("/intake-days/2026-12-03/recipe-entries", map[string]any{"mealTypeId": 1, "recipeId": 13, "servings": 1})
	days.Post("/intake-days/2026-12-04/recipe-entries", map[string]any{"mealTypeId": 1, "recipeId": 12, "servings": 2})
	days.Post("/intake-days/2026-12-04/entries", map[string]any{"mealTypeId": 1, "name": " coffee ", "calories": 35})

	got := days.Get("/intake-recent?mealTypeId=1")

	if got.Code != http.StatusOK {
		t.Fatalf("recent = %d %s", got.Code, got.Body)
	}
	if names, want := fmt.Sprint(recentOf(t, got.Body.String()).names()), "[coffee Chili Grandma's soup]"; names != want {
		t.Errorf("recent = %s, want %s", names, want)
	}
	if !strings.Contains(got.Body.String(), `"recipe":{"recipeId":12,"perServing":{"calories":500,"protein":30,"carbs":40,"fat":20},"servings":2}`) {
		t.Errorf("recent = %s, want chili with its last servings", got.Body)
	}
	if !strings.Contains(got.Body.String(), `"calories":35`) {
		t.Errorf("recent = %s, want the latest coffee", got.Body)
	}
}

func TestRecentlyUsedFoodsAreToldApartByTheirFood(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)
	days.Post("/intake-days/2026-12-01/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 3, "unit": "łyżka"})
	days.Post("/intake-days/2026-12-02/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 50, "unit": "g"})

	got := recentOf(t, days.Get("/intake-recent?mealTypeId=1").Body.String())

	if len(got.Entries) != 1 || got.Entries[0].ID != 2 {
		t.Errorf("recent = %+v, want only the newer oats entry", got.Entries)
	}
}

func TestRecentlyUsedHoldsAtMostTwenty(t *testing.T) {
	days := serveDays(t)
	for i := 1; i <= 25; i++ {
		days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": fmt.Sprintf("Meal %d", i), "calories": i})
	}

	got := recentOf(t, days.Get("/intake-recent?mealTypeId=1").Body.String())

	if len(got.Entries) != 20 || got.Entries[0].Name != "Meal 25" {
		t.Errorf("recent = %d entries %v, want 20 starting with Meal 25", len(got.Entries), got.names())
	}
	if empty := days.Get("/intake-recent?mealTypeId=3"); empty.Body.String() != `{"entries":[]}`+"\n" {
		t.Errorf("recent for a meal type without entries = %s, want none", empty.Body)
	}
}

func TestAddingARecentFoodAgainCopiesTheFoodAsItIsNow(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)
	days.Post("/intake-days/2026-12-01/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 3, "unit": "łyżka"})
	if _, err := db.Exec(`UPDATE mealprep_foods SET name = 'Porridge oats', calories = 400`); err != nil {
		t.Fatal(err)
	}

	added := days.Post("/intake-days/2026-12-05/recent-entries", map[string]any{"mealTypeId": 2, "entryId": 1})

	if added.Code != http.StatusCreated {
		t.Fatalf("add again = %d %s", added.Code, added.Body)
	}
	want := `{"id":2,"mealTypeId":2,"kind":"food","name":"Porridge oats","food":{"foodId":1,"basis":"g","per100":{"calories":400,"protein":13,"carbs":60,"fat":7},` +
		`"portions":[{"name":"łyżka","amount":10},{"name":"szklanka","amount":90}],"amount":3,"unit":"łyżka"},` +
		`"macros":{"calories":120,"protein":3.9,"carbs":18,"fat":2.1}}`
	if !strings.Contains(added.Body.String(), want) {
		t.Errorf("day = %s, want the entry %s", added.Body, want)
	}
}

func TestAddingARecentFoodAgainAfterItsDeletionUsesTheEntrysCopy(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)
	days.Post("/intake-days/2026-12-01/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 3, "unit": "łyżka"})
	if _, err := db.Exec(`DELETE FROM mealprep_foods`); err != nil {
		t.Fatal(err)
	}

	added := days.Post("/intake-days/2026-12-05/recent-entries", map[string]any{"mealTypeId": 1, "entryId": 1})

	want := strings.Replace(oatsEntry, `"id":1`, `"id":2`, 1)
	if added.Code != http.StatusCreated || !strings.Contains(added.Body.String(), want) {
		t.Errorf("add again = %d %s, want the entry %s", added.Code, added.Body, want)
	}
}

func TestAddingARecentFoodAgainKeepsTheCopyWhenItsUnitWentAway(t *testing.T) {
	days, db := serveDaysOver(t)
	addOats(t, db)
	days.Post("/intake-days/2026-12-01/food-entries", map[string]any{"mealTypeId": 1, "foodId": 1, "amount": 3, "unit": "łyżka"})
	if _, err := db.Exec(`DELETE FROM mealprep_food_portions WHERE name = 'łyżka'`); err != nil {
		t.Fatal(err)
	}

	added := days.Post("/intake-days/2026-12-05/recent-entries", map[string]any{"mealTypeId": 1, "entryId": 1})

	want := strings.Replace(oatsEntry, `"id":1`, `"id":2`, 1)
	if added.Code != http.StatusCreated || !strings.Contains(added.Body.String(), want) {
		t.Errorf("add again = %d %s, want the entry %s", added.Code, added.Body, want)
	}
}

func TestAddingARecentRecipeAgainCopiesTheRecipeAsItIsNowOrTheEntrysCopyOnceDeleted(t *testing.T) {
	days, recipes := serveDaysWithRecipes(t)
	days.Post("/intake-days/2026-12-01/recipe-entries", map[string]any{"mealTypeId": 1, "recipeId": 12, "servings": 1.5})
	recipes.recipes[0].Name = "Hot chili"
	recipes.recipes[0].Macros = macrosOf(600, 30, 40, 20)

	current := days.Post("/intake-days/2026-12-05/recent-entries", map[string]any{"mealTypeId": 1, "entryId": 1})

	wantCurrent := `{"id":2,"mealTypeId":1,"kind":"recipe","name":"Hot chili","recipe":{"recipeId":12,"perServing":{"calories":600,"protein":30,"carbs":40,"fat":20},"servings":1.5}`
	if current.Code != http.StatusCreated || !strings.Contains(current.Body.String(), wantCurrent) {
		t.Errorf("add again = %d %s, want %s", current.Code, current.Body, wantCurrent)
	}
	recipes.recipes = nil
	copied := days.Post("/intake-days/2026-12-06/recent-entries", map[string]any{"mealTypeId": 1, "entryId": 1})
	wantCopy := `{"id":3,"mealTypeId":1,"kind":"recipe","name":"Chili","recipe":{"recipeId":12,"perServing":{"calories":500,"protein":30,"carbs":40,"fat":20},"servings":1.5}`
	if copied.Code != http.StatusCreated || !strings.Contains(copied.Body.String(), wantCopy) {
		t.Errorf("add again = %d %s, want %s", copied.Code, copied.Body, wantCopy)
	}
}

func TestAddingARecentCalorieEntryAgainCopiesIt(t *testing.T) {
	days := serveDays(t)
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": "Coffee", "calories": 30, "fat": 1})

	added := days.Post("/intake-days/2026-12-05/recent-entries", map[string]any{"mealTypeId": 2, "entryId": 1})

	want := `{"id":2,"mealTypeId":2,"kind":"calorie","name":"Coffee","calories":30,"fat":1,"macros":{"calories":30,"protein":0,"carbs":0,"fat":1}}`
	if added.Code != http.StatusCreated || !strings.Contains(added.Body.String(), want) {
		t.Errorf("add again = %d %s, want %s", added.Code, added.Body, want)
	}
}

func TestAddingARecentEntryAgainNeedsAnEntryAndAMealType(t *testing.T) {
	days := serveDays(t)

	if got := days.Post("/intake-days/2026-12-05/recent-entries", map[string]any{"mealTypeId": 1, "entryId": 42}); got.Code != http.StatusNotFound {
		t.Errorf("unknown entry = %d %s, want 404", got.Code, got.Body)
	}
	days.Post("/intake-days/2026-12-01/entries", map[string]any{"mealTypeId": 1, "name": "Coffee", "calories": 30})
	got := days.Post("/intake-days/2026-12-05/recent-entries", map[string]any{"mealTypeId": 99, "entryId": 1})
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), `"location":"mealTypeId"`) {
		t.Errorf("unknown meal type = %d %s, want 422 at mealTypeId", got.Code, got.Body)
	}
}
