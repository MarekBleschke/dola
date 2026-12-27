package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// fakeLinkMemory remembers no links.
type fakeLinkMemory struct{}

func (fakeLinkMemory) RememberedLinks(context.Context) (domain.RememberedLinks, error) {
	return domain.RememberedLinks{}, nil
}

func (fakeLinkMemory) RememberLinks(context.Context, []domain.IngredientLink) error { return nil }

// knownFoods are the foods that exist, by id.
type knownFoods map[domain.FoodID]domain.Food

func (k knownFoods) Resolve(_ context.Context, ref app.FoodReference) (domain.Food, error) {
	food, found := k[ref.ID]
	if !found {
		return domain.Food{}, app.ErrFoodNotFound
	}
	return food, nil
}

// noTransactions runs work as it is, for stores with nothing to roll back.
type noTransactions struct{}

func (noTransactions) InTransaction(ctx context.Context, work func(context.Context) error) error {
	return work(ctx)
}

func newLinkingAPI(t *testing.T, foods knownFoods) humatest.TestAPI {
	t.Helper()
	_, testAPI := humatest.New(t)
	mealTypes := &fakeMealTypeStore{}
	api.Register(testAPI,
		app.NewMealTypes(mealTypes),
		app.NewRecipes(&fakeRecipeStore{}, foods, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare),
		app.NewPlans(&fakePlanStore{}, mealTypes, noTransactions{}, nil, strings.Compare, time.Now))
	return testAPI
}

var oatFood = domain.Food{
	ID: 3, Name: "Oats", Basis: domain.BasisGrams,
	Macros:   domain.Macros{Calories: 380, Protein: 13, Carbs: 60, Fat: 7},
	Portions: []domain.Portion{{Name: "łyżka", Amount: 10}},
}

func TestARecipeAnswersWithItsLinksAndComputedMacros(t *testing.T) {
	testAPI := newLinkingAPI(t, knownFoods{oatFood.ID: oatFood})

	response := testAPI.Post("/recipes", map[string]any{
		"name":     "Porridge",
		"servings": 2,
		"ingredients": []map[string]any{
			{"amount": 200, "unit": "g", "name": "oats", "foodId": 3},
			{"amount": 1, "unit": "cup", "name": "more oats", "foodId": 3},
			{"amount": 1, "name": "salt"},
		},
	})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	want := `"macroOverride":null,` +
		`"macros":{"calories":380,"protein":13,"carbs":60,"fat":7},` +
		`"computed":{"macros":{"calories":380,"protein":13,"carbs":60,"fat":7},"counted":1,"total":3},` +
		`"ingredients":[` +
		`{"amount":200,"unit":"g","name":"oats","food":{"id":3,"name":"Oats","basis":"g","macros":{"calories":380,"protein":13,"carbs":60,"fat":7},"portions":[{"name":"łyżka","amount":10}]},"counted":true},` +
		`{"amount":1,"unit":"cup","name":"more oats","food":{"id":3,"name":"Oats","basis":"g","macros":{"calories":380,"protein":13,"carbs":60,"fat":7},"portions":[{"name":"łyżka","amount":10}]},"counted":false,` +
		`"warning":"Oats is per 100 g and has no portion called cup, so this ingredient isn't counted."},` +
		`{"amount":1,"name":"salt","counted":false}],`
	if got := response.Body.String(); !strings.Contains(got, want) {
		t.Errorf("body = %s, want it to contain %s", got, want)
	}
}

func TestLinkingAFoodThatIsGoneAnswers422AtTheIngredient(t *testing.T) {
	testAPI := newLinkingAPI(t, knownFoods{})

	response := testAPI.Post("/recipes", map[string]any{
		"name":        "Porridge",
		"ingredients": []map[string]any{{"amount": 200, "unit": "g", "name": "oats", "foodId": 3}},
	})

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); !strings.Contains(got, `"location":"ingredients[0].foodId"`) {
		t.Errorf("body = %s, want the problem at ingredients[0].foodId", got)
	}
}

// With an override the computed macros are still answered, for comparing.
func TestAnOverriddenRecipeStillAnswersItsComputedMacros(t *testing.T) {
	testAPI := newLinkingAPI(t, knownFoods{oatFood.ID: oatFood})

	response := testAPI.Post("/recipes", map[string]any{
		"name":          "Porridge",
		"macroOverride": map[string]any{"calories": 300, "protein": 10, "carbs": 50, "fat": 5},
		"ingredients":   []map[string]any{{"amount": 100, "unit": "g", "name": "oats", "foodId": 3}},
	})

	want := `"macros":{"calories":300,"protein":10,"carbs":50,"fat":5},` +
		`"computed":{"macros":{"calories":380,"protein":13,"carbs":60,"fat":7},"counted":1,"total":1},`
	if got := response.Body.String(); !strings.Contains(got, want) {
		t.Errorf("body = %s, want it to contain %s", got, want)
	}
}
