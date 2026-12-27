package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var changed = time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)

// fakePlanStore holds one plan, with id 1, and the recipes it uses: a soup,
// unless recipes says otherwise.
type fakePlanStore struct {
	plan    *app.Plan
	recipes []domain.Recipe
}

func (f *fakePlanStore) ListPlans(context.Context) ([]app.Plan, error) {
	return []app.Plan{*f.plan}, nil
}

func (f *fakePlanStore) GetPlan(_ context.Context, id int64) (app.Plan, error) {
	if f.plan == nil || id != f.plan.ID {
		return app.Plan{}, app.ErrPlanNotFound
	}
	return *f.plan, nil
}

func (f *fakePlanStore) CreatePlan(_ context.Context, name string, at time.Time) (app.Plan, error) {
	f.plan = &app.Plan{ID: 1, Revision: 1, Name: name, UpdatedAt: at, Days: []app.PlanDay{}, CookOrder: []domain.RecipeID{}}
	return *f.plan, nil
}

func (f *fakePlanStore) AddPlan(_ context.Context, plan app.Plan) (app.Plan, error) {
	plan.ID = 2
	plan.Revision = 1
	plan.Current = false
	return plan, nil
}

func (f *fakePlanStore) SavePlan(_ context.Context, plan app.Plan) (app.Plan, error) {
	plan.Revision++
	plan.Current = f.plan.Current
	f.plan = &plan
	return plan, nil
}

func (f *fakePlanStore) DeletePlan(_ context.Context, id int64) error {
	if _, err := f.GetPlan(context.Background(), id); err != nil {
		return err
	}
	f.plan = nil
	return nil
}

func (f *fakePlanStore) CurrentPlan(context.Context) (*int64, error) {
	if f.plan == nil || !f.plan.Current {
		return nil, nil
	}
	return &f.plan.ID, nil
}

func (f *fakePlanStore) SetCurrentPlan(ctx context.Context, id *int64) error {
	if id == nil {
		if f.plan != nil {
			f.plan.Current = false
		}
		return nil
	}
	if _, err := f.GetPlan(ctx, *id); err != nil {
		return err
	}
	f.plan.Current = true
	return nil
}

func (f *fakePlanStore) RecipesByID(context.Context, []domain.RecipeID) ([]domain.Recipe, error) {
	if f.recipes != nil {
		return f.recipes, nil
	}
	return []domain.Recipe{{
		ID: 5, Name: "Soup", Servings: 1,
		MacroOverride: &domain.Macros{Calories: 200, Protein: 10, Carbs: 30, Fat: 4},
	}}, nil
}

func planAPI(t *testing.T, plan *app.Plan) humatest.TestAPI {
	t.Helper()
	return planAPIOver(t, &fakePlanStore{plan: plan})
}

func planAPIOver(t *testing.T, plans *fakePlanStore) humatest.TestAPI {
	t.Helper()
	_, testAPI := humatest.New(t)
	mealTypes := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 2, Name: "Lunch"}}}
	api.Register(testAPI,
		app.NewMealTypes(mealTypes),
		app.NewRecipes(&fakeRecipeStore{}, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare),
		app.NewPlans(plans, mealTypes, noTransactions{}, nil, strings.Compare, func() time.Time { return changed }))
	return testAPI
}

func storedPlan() *app.Plan {
	soup := domain.RecipeID(5)
	return &app.Plan{
		ID: 1, Revision: 3, Name: "Week", Current: true, UpdatedAt: changed,
		Days: []app.PlanDay{{ID: 11, Label: "Mon", Meals: []app.PlanMeal{
			{ID: 21, MealTypeID: 2, RecipeID: &soup, Servings: 1.5},
			{ID: 22, MealTypeID: 2, PlaceholderName: "Toast", Servings: 1},
		}}},
		CookOrder: []domain.RecipeID{5},
	}
}

const storedDocument = `{"id":1,"revision":3,"name":"Week","current":true,` +
	`"days":[{"id":11,"label":"Mon","meals":[` +
	`{"id":21,"mealTypeId":2,"recipeId":5,"servings":1.5},` +
	`{"id":22,"mealTypeId":2,"recipeId":null,"placeholderName":"Toast","servings":1}]}],` +
	`"cookOrder":[5]}` + "\n"

func TestDuplicatingAPlanAnswersWithTheCopy(t *testing.T) {
	response := planAPI(t, storedPlan()).Post("/plans/1/duplicate", map[string]any{"name": "Week 46"})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	want := `{"id":2,"revision":1,"name":"Week 46","current":false,` +
		`"days":[{"id":11,"label":"Mon","meals":[` +
		`{"id":21,"mealTypeId":2,"recipeId":5,"servings":1.5},` +
		`{"id":22,"mealTypeId":2,"recipeId":null,"placeholderName":"Toast","servings":1}]}],` +
		`"cookOrder":[5]}` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestDuplicatingNeedsNoName(t *testing.T) {
	tests := map[string][]any{
		"an empty body": {map[string]any{}},
		"no body":       {},
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			response := planAPI(t, storedPlan()).Post("/plans/1/duplicate", body...)

			if response.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
			}
			var copied struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &copied); err != nil {
				t.Fatal(err)
			}
			if copied.Name != "Week (copy)" {
				t.Errorf("name = %q, want %q", copied.Name, "Week (copy)")
			}
		})
	}
}

func TestDuplicatingUnderABlankNameIsRefusedAtTheName(t *testing.T) {
	response := planAPI(t, storedPlan()).Post("/plans/1/duplicate", map[string]any{"name": "  "})

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
	}
	if !strings.Contains(response.Body.String(), `"location":"name"`) {
		t.Errorf("body = %s, want a problem at name", response.Body)
	}
}

func TestDuplicatingAMissingPlanIsNotFound(t *testing.T) {
	response := planAPI(t, storedPlan()).Post("/plans/9/duplicate")

	if response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}

func TestListingPlansAnswersWithTheContractsShape(t *testing.T) {
	response := planAPI(t, storedPlan()).Get("/plans")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	// The warnings are the placeholder, and 1.5 servings of a soup that makes 1.
	want := `[{"id":1,"name":"Week","current":true,"dayCount":1,"recipeCount":1,"warningCount":2,` +
		`"updatedAt":"2026-11-06T12:00:00Z"}]` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestCreatingAPlanAnswers201WithTheDocument(t *testing.T) {
	response := planAPI(t, nil).Post("/plans", map[string]any{"name": "Week"})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	want := `{"id":1,"revision":1,"name":"Week","current":false,"days":[],"cookOrder":[]}` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestGettingAPlanAnswersWithTheWholeDocument(t *testing.T) {
	response := planAPI(t, storedPlan()).Get("/plans/1")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if got := response.Body.String(); got != storedDocument {
		t.Errorf("body = %s, want %s", got, storedDocument)
	}
}

func TestViewingAPlanAnswersWithItsSummary(t *testing.T) {
	plan := storedPlan()
	plan.Days = append(plan.Days, app.PlanDay{ID: 12, Label: "Tue", Meals: []app.PlanMeal{}})

	response := planAPI(t, plan).Get("/plans/1/view")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	want := `{"plan":{"id":1,"name":"Week","current":true,"updatedAt":"2026-11-06T12:00:00Z"},` +
		`"groceries":{"items":[]},"summary":{"days":[` +
		`{"id":11,"label":"Mon","macros":{"calories":300,"protein":15,"carbs":45,"fat":6},"meals":[` +
		`{"id":21,"mealType":"Lunch","recipeId":5,"name":"Soup","placeholder":false,"servings":1.5,` +
		`"macros":{"calories":300,"protein":15,"carbs":45,"fat":6}},` +
		`{"id":22,"mealType":"Lunch","recipeId":null,"name":"Toast","placeholder":true,"servings":1,` +
		`"macros":{"calories":0,"protein":0,"carbs":0,"fat":0}}]},` +
		`{"id":12,"label":"Tue","macros":{"calories":0,"protein":0,"carbs":0,"fat":0},"meals":[]}],` +
		`"averagePerDay":{"calories":150,"protein":7.5,"carbs":22.5,"fat":3}},` +
		`"warnings":[` +
		`{"code":"placeholder_meal","message":"placeholder meal \"Toast\" has no recipe","location":{"day":0,"meal":1}},` +
		`{"code":"leftovers","message":"Soup: total servings (1.5) is not a multiple of the recipe's servings (1)",` +
		`"location":{"recipeId":5,"day":0,"meal":0}}],` +
		`"guide":{"recipes":[{"number":1,"recipeId":5,"name":"Soup","placed":true,` +
		`"totalServings":1.5,"recipeServings":1,"leftovers":true,"ingredients":[],"description":""}]}}` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestViewingAPlanWithNoDaysAnswersWithAnEmptySummary(t *testing.T) {
	plan := storedPlan()
	plan.Days = []app.PlanDay{}

	response := planAPI(t, plan).Get("/plans/1/view")

	want := `"summary":{"days":[],"averagePerDay":{"calories":0,"protein":0,"carbs":0,"fat":0}},"warnings":[],"guide":{"recipes":[]}}` + "\n"
	if got := response.Body.String(); !strings.HasSuffix(got, want) {
		t.Errorf("body = %s, want it to end with %s", got, want)
	}
}

func TestAUnitCaseClashIsLocatedAtItsIngredient(t *testing.T) {
	flour := func(unit string) []domain.Ingredient {
		return []domain.Ingredient{{Amount: 1, Unit: "tbsp", Name: "yeast"}, {Amount: 2, Unit: unit, Name: "flour"}}
	}
	bread, cake := domain.RecipeID(5), domain.RecipeID(6)
	plan := storedPlan()
	plan.Days = []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{
		{MealTypeID: 2, RecipeID: &bread, Servings: 1},
		{MealTypeID: 2, RecipeID: &cake, Servings: 1},
	}}}
	plan.CookOrder = []domain.RecipeID{5, 6}
	testAPI := planAPIOver(t, &fakePlanStore{plan: plan, recipes: []domain.Recipe{
		{ID: bread, Name: "Bread", Servings: 1, MacroOverride: &domain.Macros{}, Ingredients: flour("Cups")},
		{ID: cake, Name: "Cake", Servings: 1, MacroOverride: &domain.Macros{}, Ingredients: flour("cups")},
	}})

	response := testAPI.Get("/plans/1/view")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	want := `"warnings":[{"code":"unit_case_clash","message":"ingredient name \"flour\" appears with units ` +
		`\"Cups\" and \"cups\", which differ only in capitalisation; they are listed separately",` +
		`"location":{"recipeId":6,"day":0,"meal":1,"ingredient":1}}]`
	if got := response.Body.String(); !strings.Contains(got, want) {
		t.Errorf("body = %s, want it to hold %s", got, want)
	}
}

func TestAMealWithUnknownMacrosAnswersNullMacrosAndAWarning(t *testing.T) {
	plan := storedPlan()
	plan.Days[0].Meals = plan.Days[0].Meals[:1]
	plan.Days[0].Meals[0].Servings = 1
	testAPI := planAPIOver(t, &fakePlanStore{plan: plan, recipes: []domain.Recipe{
		{ID: 5, Name: "Soup", Servings: 1},
	}})

	response := testAPI.Get("/plans/1/view")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	for _, want := range []string{
		`{"id":11,"label":"Mon","macros":{"calories":0,"protein":0,"carbs":0,"fat":0},"meals":[` +
			`{"id":21,"mealType":"Lunch","recipeId":5,"name":"Soup","placeholder":false,"servings":1,"macros":null}]}`,
		`"warnings":[{"code":"unknown_macros","message":"Soup has unknown macros, so it adds nothing to the totals",` +
			`"location":{"recipeId":5,"day":0,"meal":0}}]`,
	} {
		if got := response.Body.String(); !strings.Contains(got, want) {
			t.Errorf("body = %s, want it to hold %s", got, want)
		}
	}
}

func TestViewingAnUnknownPlanAnswers404(t *testing.T) {
	response := planAPI(t, storedPlan()).Get("/plans/2/view")

	if response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}

func TestAPlanReadCanBeSentStraightBack(t *testing.T) {
	testAPI := planAPI(t, storedPlan())
	var document map[string]any
	if err := json.Unmarshal([]byte(storedDocument), &document); err != nil {
		t.Fatal(err)
	}
	document["name"] = "Renamed"
	document["current"] = false
	document["id"] = 99

	response := testAPI.Put("/plans/1", document)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	var got struct {
		ID       int64  `json:"id"`
		Revision int64  `json:"revision"`
		Name     string `json:"name"`
		Current  bool   `json:"current"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	// The path says which plan it is, and only the current plan's own endpoint
	// changes what's current.
	if got.ID != 1 || got.Revision != 4 || got.Name != "Renamed" || !got.Current {
		t.Errorf("body = %+v, want plan 1 at revision 4, renamed and still current", got)
	}
}

func TestASaveKeepsTheDaysAndMealsItNamesByID(t *testing.T) {
	response := planAPI(t, storedPlan()).Put("/plans/1", map[string]any{
		"revision": 3, "name": "Week", "cookOrder": []any{},
		"days": []any{map[string]any{"id": 11, "label": "Monday", "meals": []any{
			map[string]any{"id": 22, "mealTypeId": 2, "recipeId": nil, "placeholderName": "Rice", "servings": 2},
		}}},
	})

	want := `"days":[{"id":11,"label":"Monday","meals":[{"id":22,"mealTypeId":2,"recipeId":null,"placeholderName":"Rice","servings":2}]}]`
	if got := response.Body.String(); response.Code != http.StatusOK || !strings.Contains(got, want) {
		t.Errorf("response = %d %s, want 200 with %s", response.Code, got, want)
	}
}

func TestAnIDThatIsNotOneAnswers422AtItsPath(t *testing.T) {
	for _, id := range []any{99, 0, -11, "11"} {
		response := planAPI(t, storedPlan()).Put("/plans/1", map[string]any{
			"revision": 3, "name": "Week", "cookOrder": []any{},
			"days": []any{map[string]any{"id": id, "label": "Mon", "meals": []any{}}},
		})
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `days[0].id"`) {
			t.Errorf("id %v answers %d %s, want 422 at days[0].id", id, response.Code, response.Body)
		}
	}
}

func TestAStaleRevisionAnswers409(t *testing.T) {
	response := planAPI(t, storedPlan()).Put("/plans/1", map[string]any{
		"revision": 2, "name": "Late", "days": []any{}, "cookOrder": []any{},
	})

	if response.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409: %s", response.Code, response.Body)
	}
}

func TestInvalidPlansAnswer422WithEveryProblemsPathIntoTheBody(t *testing.T) {
	response := planAPI(t, storedPlan()).Put("/plans/1", map[string]any{
		"revision": 3, "name": " ", "cookOrder": []any{},
		"days": []any{map[string]any{"label": "Mon", "meals": []any{
			map[string]any{"mealTypeId": 2, "recipeId": nil, "placeholderName": "Toast", "servings": 0},
		}}},
	})

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
	}
	var got struct {
		Errors []struct {
			Location string `json:"location"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Errors) != 2 || got.Errors[0].Location != "name" || got.Errors[1].Location != "days[0].meals[0].servings" {
		t.Errorf("errors = %+v, want name and days[0].meals[0].servings", got.Errors)
	}
}

func TestDeletingAPlanAnswers204ThenItIsGone(t *testing.T) {
	testAPI := planAPI(t, storedPlan())

	if response := testAPI.Delete("/plans/1"); response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", response.Code, response.Body)
	}
	if response := testAPI.Get("/plans/1"); response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}

func TestReadingTheCurrentPlanAnswersWithItsID(t *testing.T) {
	response := planAPI(t, storedPlan()).Get("/current-plan")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"planId":1}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestReadingTheCurrentPlanAnswersNullWhenThereIsNone(t *testing.T) {
	plan := storedPlan()
	plan.Current = false

	response := planAPI(t, plan).Get("/current-plan")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"planId":null}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestSettingTheCurrentPlanAnswersWithWhatIsNowCurrent(t *testing.T) {
	plan := storedPlan()
	plan.Current = false
	testAPI := planAPI(t, plan)

	response := testAPI.Put("/current-plan", map[string]any{"planId": 1})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"planId":1}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if got, want := testAPI.Get("/current-plan").Body.String(), `{"planId":1}`+"\n"; got != want {
		t.Errorf("read back = %s, want %s", got, want)
	}
}

func TestSettingTheCurrentPlanToNullLeavesNone(t *testing.T) {
	testAPI := planAPI(t, storedPlan())

	response := testAPI.Put("/current-plan", map[string]any{"planId": nil})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"planId":null}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if got, want := testAPI.Get("/current-plan").Body.String(), `{"planId":null}`+"\n"; got != want {
		t.Errorf("read back = %s, want %s", got, want)
	}
}

func TestSettingAnUnknownPlanCurrentAnswers422AtPlanID(t *testing.T) {
	response := planAPI(t, storedPlan()).Put("/current-plan", map[string]any{"planId": 7})

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
	}
	var got struct {
		Errors []struct {
			Location string `json:"location"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Errors) != 1 || got.Errors[0].Location != "planId" {
		t.Errorf("errors = %+v, want one at planId", got.Errors)
	}
}

func TestSettingTheCurrentPlanNeedsPlanIDEvenIfNull(t *testing.T) {
	testAPI := planAPI(t, storedPlan())

	response := testAPI.Put("/current-plan", map[string]any{})

	if response.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422: %s", response.Code, response.Body)
	}
	if got, want := testAPI.Get("/current-plan").Body.String(), `{"planId":1}`+"\n"; got != want {
		t.Errorf("read back = %s, want %s", got, want)
	}
}

func TestAnUnknownPlanAnswers404(t *testing.T) {
	testAPI := planAPI(t, storedPlan())
	body := map[string]any{"revision": 1, "name": "Week", "days": []any{}, "cookOrder": []any{}}

	for name, response := range map[string]int{
		"GET":    testAPI.Get("/plans/7").Code,
		"PUT":    testAPI.Put("/plans/7", body).Code,
		"DELETE": testAPI.Delete("/plans/7").Code,
	} {
		if response != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", name, response)
		}
	}
}

func TestCurrentPlanViewAnswersWithTheView(t *testing.T) {
	testAPI := planAPI(t, storedPlan())
	response := testAPI.Get("/current-plan/view")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	var body struct {
		View map[string]json.RawMessage `json:"view"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body.View["extras"]; ok {
		t.Fatal("PlanView must not contain extras")
	}
	want := strings.TrimSpace(testAPI.Get("/plans/1/view").Body.String())
	if got := string(response.Body.Bytes()); !strings.Contains(got, `"view":`+want) {
		t.Fatalf("body = %s, want the current plan's complete view", got)
	}
}

func TestCurrentPlanViewWithoutACurrentPlanAnswersNull(t *testing.T) {
	response := planAPI(t, nil).Get("/current-plan/view")
	if response.Code != http.StatusOK || response.Body.String() != "{\"view\":null}\n" {
		t.Fatalf("response = %d %s", response.Code, response.Body)
	}
}

func TestAPlanViewIncludesItsGroceryList(t *testing.T) {
	response := planAPI(t, storedPlan()).Get("/plans/1/view")
	if !strings.Contains(response.Body.String(), `"groceries":{"items":[]}`) {
		t.Fatalf("body = %s, want the empty grocery list", response.Body)
	}
}

func TestNonCurrentPlanGuideIsReadableWithoutACurrentPlan(t *testing.T) {
	plan := storedPlan()
	plan.Current = false
	testAPI := planAPI(t, plan)
	response := testAPI.Get("/plans/1/view")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	var body struct {
		Plan struct {
			ID      int64 `json:"id"`
			Current bool  `json:"current"`
		} `json:"plan"`
		Guide struct {
			Recipes []struct {
				Name          string  `json:"name"`
				TotalServings float64 `json:"totalServings"`
			} `json:"recipes"`
		} `json:"guide"`
		Warnings []json.RawMessage `json:"warnings"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Plan.ID != 1 || body.Plan.Current || len(body.Guide.Recipes) != 1 || body.Guide.Recipes[0].Name != "Soup" || body.Guide.Recipes[0].TotalServings != 1.5 || len(body.Warnings) != 2 {
		t.Fatalf("unexpected guide: %s", response.Body)
	}
	if got := testAPI.Get("/current-plan/view").Body.String(); got != "{\"view\":null}\n" {
		t.Fatalf("reading a guide changed the current plan: %s", got)
	}
}
