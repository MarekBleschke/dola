package api_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// fakeRecipeStore holds at most one recipe, with id 7, and a library of its own.
// The only variant group it knows is Owsianka, with id 3.
type fakeRecipeStore struct {
	document  *app.RecipeDocument
	summaries []app.RecipeSummary
}

func (f *fakeRecipeStore) ListRecipes(context.Context) ([]app.RecipeSummary, error) {
	return f.summaries, nil
}

// nameGroup names the recipe's group, or refuses one it doesn't know.
func nameGroup(recipe *domain.Recipe) error {
	if recipe.VariantGroup == nil {
		return nil
	}
	if recipe.VariantGroup.ID != 3 {
		return app.ErrVariantGroupNotFound
	}
	recipe.VariantGroup.Name = "Owsianka"
	return nil
}

func (f *fakeRecipeStore) CreateRecipe(_ context.Context, recipe domain.Recipe) (app.RecipeDocument, error) {
	if err := nameGroup(&recipe); err != nil {
		return app.RecipeDocument{}, err
	}
	recipe.ID = 7
	f.document = &app.RecipeDocument{Recipe: recipe, Revision: 1, UsedBy: []app.RecipeUse{}}
	return *f.document, nil
}

func (f *fakeRecipeStore) Recipe(_ context.Context, id domain.RecipeID) (app.RecipeDocument, error) {
	if f.document == nil || id != f.document.ID {
		return app.RecipeDocument{}, app.ErrRecipeNotFound
	}
	return *f.document, nil
}

func (f *fakeRecipeStore) UpdateRecipe(ctx context.Context, recipe domain.Recipe, revision int64) (app.RecipeDocument, error) {
	document, err := f.Recipe(ctx, recipe.ID)
	if err != nil {
		return app.RecipeDocument{}, err
	}
	if document.Revision != revision {
		return app.RecipeDocument{}, app.ErrStaleRecipe
	}
	if err := nameGroup(&recipe); err != nil {
		return app.RecipeDocument{}, err
	}
	document.Recipe = recipe
	document.Revision++
	f.document = &document
	return document, nil
}

func newRecipeAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	return newLibraryAPI(t, nil)
}

func newLibraryAPI(t *testing.T, summaries []app.RecipeSummary) humatest.TestAPI {
	t.Helper()
	_, testAPI := humatest.New(t)
	mealTypes := &fakeMealTypeStore{}
	api.Register(testAPI,
		app.NewMealTypes(mealTypes),
		app.NewRecipes(&fakeRecipeStore{summaries: summaries}, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare),
		app.NewPlans(&fakePlanStore{}, mealTypes, noTransactions{}, nil, strings.Compare, time.Now))
	return testAPI
}

const wholeRecipe = `{"id":7,"revision":1,"name":"Lentil soup","servings":1.5,"tags":["vegan"],` +
	`"macroOverride":{"calories":320,"protein":18,"carbs":45,"fat":6},` +
	`"macros":{"calories":320,"protein":18,"carbs":45,"fat":6},` +
	`"computed":{"macros":null,"counted":0,"total":2},` +
	`"ingredients":[{"amount":500,"unit":"g","name":"lentils","counted":false},{"amount":2,"name":"lemons","counted":false}],` +
	`"description":"Simmer.","usedBy":[],"variantGroup":null}` + "\n"

var wholeRecipeRequest = map[string]any{
	"name":          "Lentil soup",
	"servings":      1.5,
	"tags":          []string{"vegan"},
	"macroOverride": map[string]any{"calories": 320, "protein": 18, "carbs": 45, "fat": 6},
	"ingredients": []map[string]any{
		{"amount": 500, "unit": "g", "name": "lentils"},
		{"amount": 2, "name": "lemons"},
	},
	"description": "Simmer.",
}

// savedFrom is the whole recipe as a PUT sends it, from revision.
func savedFrom(revision int) map[string]any {
	body := maps.Clone(wholeRecipeRequest)
	body["revision"] = revision
	return body
}

func TestCreatingARecipeAnswersWithTheWholeDocument(t *testing.T) {
	testAPI := newRecipeAPI(t)

	response := testAPI.Post("/recipes", wholeRecipeRequest)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); got != wholeRecipe {
		t.Errorf("body = %s, want %s", got, wholeRecipe)
	}
}

func TestReadingARecipeAnswersWithTheWholeDocument(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)

	response := testAPI.Get("/recipes/7")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); got != wholeRecipe {
		t.Errorf("body = %s, want %s", got, wholeRecipe)
	}
}

func TestSavingARecipeAnswersWithItsNewRevision(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)

	response := testAPI.Put("/recipes/7", savedFrom(1))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if want := strings.Replace(wholeRecipe, `"revision":1`, `"revision":2`, 1); response.Body.String() != want {
		t.Errorf("body = %s, want %s", response.Body, want)
	}
}

func TestAStaleSaveAnswers409AndLeavesTheNewerRecipeIntact(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)
	newer := savedFrom(1)
	newer["name"] = "Dal"
	testAPI.Put("/recipes/7", newer)

	response := testAPI.Put("/recipes/7", savedFrom(1))

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", response.Code, response.Body)
	}
	if got := response.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := testAPI.Get("/recipes/7").Body.String(); !strings.Contains(got, `"revision":2,"name":"Dal"`) {
		t.Errorf("stored = %s, want revision 2 named Dal", got)
	}
}

func TestASaveFromARevisionAheadOfTheRecipeAnswers409(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)

	if response := testAPI.Put("/recipes/7", savedFrom(5)); response.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409: %s", response.Code, response.Body)
	}
}

func TestAStaleSaveAnswers409EvenWhenItsDocumentIsInvalid(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)
	testAPI.Put("/recipes/7", savedFrom(1))
	invalid := savedFrom(1)
	invalid["name"] = ""

	if response := testAPI.Put("/recipes/7", invalid); response.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409: %s", response.Code, response.Body)
	}
}

func TestASaveMustSendItsRevision(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)

	response := testAPI.Put("/recipes/7", wholeRecipeRequest)

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
	}
	if got := testAPI.Get("/recipes/7").Body.String(); got != wholeRecipe {
		t.Errorf("stored = %s, want it untouched", got)
	}
}

func TestCreatingARecipeTakesNoRevision(t *testing.T) {
	testAPI := newRecipeAPI(t)

	response := testAPI.Post("/recipes", savedFrom(4))

	if response.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422: %s", response.Code, response.Body)
	}
}

func TestAnUnknownRecipeAnswers404(t *testing.T) {
	testAPI := newRecipeAPI(t)

	if response := testAPI.Get("/recipes/99"); response.Code != http.StatusNotFound {
		t.Errorf("GET status = %d, want 404", response.Code)
	}
	if response := testAPI.Put("/recipes/99", savedFrom(1)); response.Code != http.StatusNotFound {
		t.Errorf("PUT status = %d, want 404", response.Code)
	}
}

func TestAnInvalidRecipeAnswers422WithEveryProblemAtItsField(t *testing.T) {
	testAPI := newRecipeAPI(t)

	response := testAPI.Post("/recipes", map[string]any{
		"name":        "",
		"servings":    0,
		"ingredients": []map[string]any{{"unit": "g"}},
	})

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
	}
	if got := response.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q", got)
	}
	var problem struct {
		Errors []struct {
			Location string `json:"location"`
			Message  string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	var locations []string
	for _, detail := range problem.Errors {
		locations = append(locations, detail.Location)
		if detail.Message == "" {
			t.Errorf("no message at %s", detail.Location)
		}
	}
	want := "name servings ingredients[0].amount ingredients[0].name"
	if got := strings.Join(locations, " "); got != want {
		t.Errorf("locations = %q, want %q", got, want)
	}
}

func TestARecipeNeedsOnlyItsName(t *testing.T) {
	testAPI := newRecipeAPI(t)

	response := testAPI.Post("/recipes", map[string]any{"name": "Toast"})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); !strings.Contains(got, `"servings":1,`) {
		t.Errorf("body = %s, want servings of 1", got)
	}
}

// A recipe saved without a macro override has unknown macros, never zeros.
func TestARecipeWithoutAnOverrideAnswersUnknownMacros(t *testing.T) {
	testAPI := newRecipeAPI(t)

	response := testAPI.Post("/recipes", map[string]any{"name": "Toast"})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); !strings.Contains(got, `"macroOverride":null,"macros":null,`) {
		t.Errorf("body = %s, want no override and unknown macros", got)
	}
}

func TestSavingWithoutTheOverrideClearsIt(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)
	body := savedFrom(1)
	delete(body, "macroOverride")

	response := testAPI.Put("/recipes/7", body)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); !strings.Contains(got, `"macroOverride":null,"macros":null,`) {
		t.Errorf("body = %s, want the override cleared", got)
	}
}

// The override is one set: all four values or none.
func TestAnOverrideMissingAValueAnswers422(t *testing.T) {
	testAPI := newRecipeAPI(t)

	response := testAPI.Post("/recipes", map[string]any{
		"name":          "Toast",
		"macroOverride": map[string]any{"calories": 300, "protein": 10, "carbs": 40},
	})

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); !strings.Contains(got, `body.macroOverride`) || !strings.Contains(got, `fat`) {
		t.Errorf("body = %s, want the missing fat reported at the override", got)
	}
}

func TestTheRecipeListAnswersWithTheContractsShape(t *testing.T) {
	testAPI := newLibraryAPI(t, []app.RecipeSummary{
		{ID: 8, Name: "Toast", Servings: 1, Tags: []string{}, VariantGroup: &domain.VariantGroup{ID: 3, Name: "Breakfast toast"}},
		{
			ID:              7,
			Name:            "Lentil soup",
			Servings:        1.5,
			Tags:            []string{"vegan"},
			MacroOverride:   &domain.Macros{Calories: 320, Protein: 18, Carbs: 45, Fat: 6},
			IngredientCount: 2,
			UsedByPlanCount: 3,
		},
	})

	response := testAPI.Get("/recipes")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	want := `[{"id":7,"name":"Lentil soup","servings":1.5,"tags":["vegan"],` +
		`"macros":{"calories":320,"protein":18,"carbs":45,"fat":6},"ingredientCount":2,"usedByPlanCount":3,"variantGroup":null},` +
		`{"id":8,"name":"Toast","servings":1,"tags":[],` +
		`"macros":null,"ingredientCount":0,"usedByPlanCount":0,"variantGroup":{"id":3,"name":"Breakfast toast"}}]` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

// The query follows the recipe search's rule, which the use case's tests cover.
func TestTheRecipeListTakesAQueryThatCountsVariantGroupNames(t *testing.T) {
	testAPI := newLibraryAPI(t, []app.RecipeSummary{
		{ID: 7, Name: "Lentil soup", Servings: 1, Tags: []string{}},
		{ID: 8, Name: "Toast", Servings: 1, Tags: []string{}, VariantGroup: &domain.VariantGroup{ID: 3, Name: "Breakfast"}},
	})

	for query, want := range map[string][]int64{"sou%20len": {7}, "break": {8}, "pancake": {}, "": {7, 8}} {
		response := testAPI.Get("/recipes?q=" + query)
		var rows []struct{ ID int64 }
		if err := json.Unmarshal(response.Body.Bytes(), &rows); err != nil || rows == nil {
			t.Fatalf("q=%s: status %d, body %s", query, response.Code, response.Body)
		}
		got := []int64{}
		for _, row := range rows {
			got = append(got, row.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("q=%s returned IDs %v, want %v", query, got, want)
		}
	}
}

func TestAnEmptyRecipeListIsAnEmptyArray(t *testing.T) {
	response := newLibraryAPI(t, []app.RecipeSummary{}).Get("/recipes")

	if got := response.Body.String(); got != "[]\n" {
		t.Errorf("body = %q, want an empty array", got)
	}
}

func (f *fakeRecipeStore) DeleteRecipe(ctx context.Context, id domain.RecipeID) error {
	if _, err := f.Recipe(ctx, id); err != nil {
		return err
	}
	f.document = nil
	return nil
}

func TestDeletingARecipeAnswersNoContentThenNotFound(t *testing.T) {
	api := newRecipeAPI(t)
	api.Post("/recipes", strings.NewReader(`{"name":"Soup"}`))
	if got := api.Delete("/recipes/7"); got.Code != http.StatusNoContent || got.Body.Len() != 0 {
		t.Fatalf("delete: %d %s", got.Code, got.Body)
	}
	if got := api.Get("/recipes/7"); got.Code != http.StatusNotFound {
		t.Fatalf("read: %d", got.Code)
	}
	if got := api.Delete("/recipes/7"); got.Code != http.StatusNotFound {
		t.Fatalf("second delete: %d", got.Code)
	}
}

func TestAddingARecipeToAVariantGroupAndRemovingItAnswersWithTheRecipe(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)

	added := testAPI.Put("/variant-groups/3/recipes/7")
	if added.Code != http.StatusOK || !strings.Contains(added.Body.String(), `"variantGroup":{"id":3,"name":"Owsianka"}`) {
		t.Fatalf("add: status = %d, body = %s", added.Code, added.Body)
	}
	if missing := testAPI.Delete("/variant-groups/4/recipes/7"); missing.Code != http.StatusNotFound {
		t.Errorf("removing from a group the recipe isn't in: status = %d, want 404", missing.Code)
	}
	removed := testAPI.Delete("/variant-groups/3/recipes/7")
	if removed.Code != http.StatusOK || !strings.Contains(removed.Body.String(), `"variantGroup":null`) {
		t.Errorf("remove: status = %d, body = %s", removed.Code, removed.Body)
	}
}

func TestAddingARecipeToAVariantGroupRefusesAnUnknownRecipeOrGroup(t *testing.T) {
	testAPI := newRecipeAPI(t)
	testAPI.Post("/recipes", wholeRecipeRequest)

	if got := testAPI.Put("/variant-groups/3/recipes/99").Code; got != http.StatusNotFound {
		t.Errorf("unknown recipe: status = %d, want 404", got)
	}
	if got := testAPI.Put("/variant-groups/99/recipes/7").Code; got != http.StatusNotFound {
		t.Errorf("unknown group: status = %d, want 404", got)
	}
}
