package api_test

import (
	"net/http"
	"strings"
	"testing"
)

// egg is a custom ingredient's new Food, with portion when it isn't nil.
func egg(portion map[string]any) map[string]any {
	food := map[string]any{
		"name":   "Jajko",
		"basis":  "g",
		"macros": map[string]any{"calories": 140, "protein": 12.5, "carbs": 0.7, "fat": 9.7},
	}
	if portion != nil {
		food["portion"] = portion
	}
	return food
}

func TestACustomIngredientWithMacrosCreatesANewFoodAndCountsWithIt(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)

	created := testAPI.Post("/recipes", map[string]any{
		"name": "Jajecznica",
		"ingredients": []map[string]any{
			{"amount": 2, "unit": "szt", "name": "Jajko", "newFood": egg(map[string]any{"name": "szt", "amount": 50})},
		},
	})

	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body)
	}
	for _, want := range []string{
		`"ingredients":[{"amount":2,"unit":"szt","name":"Jajko","food":{"id":1,"name":"Jajko","basis":"g","macros":{"calories":140,"protein":12.5,"carbs":0.7,"fat":9.7},"portions":[{"name":"szt","amount":50}]},"counted":true}]`,
		`"computed":{"macros":{"calories":140,"protein":12.5,"carbs":0.7,"fat":9.7},"counted":1,"total":1}`,
	} {
		if got := created.Body.String(); !strings.Contains(got, want) {
			t.Errorf("body = %s, want it to contain %s", got, want)
		}
	}
	food := testAPI.Get("/foods/1").Body.String()
	if want := `"portions":[{"name":"szt","amount":50}]`; !strings.Contains(food, want) {
		t.Errorf("food = %s, want it to contain %s", food, want)
	}
}

func TestACustomIngredientAlwaysCreatesAFoodAndItsNameRemembersTheNewest(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)
	if mine := testAPI.Post("/foods", egg(nil)); mine.Code != http.StatusCreated {
		t.Fatalf("food = %d %s", mine.Code, mine.Body)
	}

	created := testAPI.Post("/recipes", map[string]any{
		"name":        "Jajecznica",
		"ingredients": []map[string]any{{"amount": 100, "unit": "g", "name": "Jajko", "newFood": egg(nil)}},
	})
	typed := testAPI.Post("/recipes", map[string]any{
		"name":        "Sałatka",
		"ingredients": []map[string]any{{"amount": 50, "unit": "g", "name": "jajko"}},
	})

	want := `"food":{"id":2,"name":"Jajko","basis":"g","macros":{"calories":140,"protein":12.5,"carbs":0.7,"fat":9.7},"portions":[]}`
	for name, saved := range map[string]string{"custom": created.Body.String(), "typed": typed.Body.String()} {
		if !strings.Contains(saved, want) {
			t.Errorf("%s recipe = %s, want it to contain %s", name, saved, want)
		}
	}
	if got := foodCount(t, testAPI); got != 2 {
		t.Errorf("foods = %d, want 2", got)
	}
}

func TestACustomIngredientInAUnitWithoutItsGramsIsNotCounted(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)

	created := testAPI.Post("/recipes", map[string]any{
		"name":        "Jajecznica",
		"ingredients": []map[string]any{{"amount": 2, "unit": "szt", "name": "Jajko", "newFood": egg(nil)}},
	})

	want := `"food":{"id":1,"name":"Jajko","basis":"g","macros":{"calories":140,"protein":12.5,"carbs":0.7,"fat":9.7},"portions":[]},"counted":false,"warning":"Jajko is per 100 g and has no portion called szt, so this ingredient isn't counted."`
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), want) {
		t.Errorf("create = %d %s, want it to contain %s", created.Code, created.Body, want)
	}
}

func TestANewFoodsProblemsAreAtItsIngredientAndNothingIsSaved(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)
	unnamed := egg(map[string]any{"name": "szt", "amount": 0})
	unnamed["name"] = " "

	refused := testAPI.Post("/recipes", map[string]any{
		"name": "Jajecznica",
		"ingredients": []map[string]any{
			{"amount": 2, "unit": "szt", "name": "Jajko", "newFood": egg(nil)},
			{"amount": 2, "unit": "szt", "name": "Jajko", "newFood": unnamed},
		},
	})

	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("create = %d %s, want 422", refused.Code, refused.Body)
	}
	for _, want := range []string{
		`{"message":"Enter a food name.","location":"ingredients[1].newFood.name"}`,
		`{"message":"Enter an amount above 0.","location":"ingredients[1].newFood.portion.amount"}`,
	} {
		if got := refused.Body.String(); !strings.Contains(got, want) {
			t.Errorf("body = %s, want it to contain %s", got, want)
		}
	}
	if got := foodCount(t, testAPI); got != 0 {
		t.Errorf("foods = %d, want none", got)
	}
}

func TestAnIngredientNamesOneFoodAtMost(t *testing.T) {
	testAPI := serveMealPrepWithCatalog(t)

	refused := testAPI.Post("/recipes", map[string]any{
		"name":        "Owsianka",
		"ingredients": []map[string]any{{"amount": 60, "unit": "g", "name": "Oats, raw", "catalogKey": oatsWithoutBarcode, "newFood": egg(nil)}},
	})

	want := `{"message":"Choose one food: a food, a Catalog product or a new food, or Don't count.","location":"ingredients[0].foodId"}`
	if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), want) {
		t.Errorf("create = %d %s, want it to contain %s", refused.Code, refused.Body, want)
	}
}
