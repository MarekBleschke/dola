package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

type fakeMealTypeStore struct {
	mealTypes []app.MealType
}

func (f *fakeMealTypeStore) ListMealTypes(context.Context) ([]app.MealType, error) {
	return f.mealTypes, nil
}

func (f *fakeMealTypeStore) AddMealType(_ context.Context, name string) (app.MealType, error) {
	added := app.MealType{ID: 7, Name: name}
	f.mealTypes = append(f.mealTypes, added)
	return added, nil
}

func (f *fakeMealTypeStore) RenameMealType(_ context.Context, id int64, name string) error {
	for i := range f.mealTypes {
		if f.mealTypes[i].ID == id {
			f.mealTypes[i].Name = name
			return nil
		}
	}
	return errors.New("the use case should have found this meal type")
}

func (f *fakeMealTypeStore) ReorderMealTypes(_ context.Context, ids []int64) error {
	reordered := make([]app.MealType, 0, len(ids))
	for _, id := range ids {
		for _, mealType := range f.mealTypes {
			if mealType.ID == id {
				reordered = append(reordered, mealType)
			}
		}
	}
	f.mealTypes = reordered
	return nil
}

func (f *fakeMealTypeStore) DeleteMealType(_ context.Context, id int64, reassignTo *int64) error {
	var moved int
	f.mealTypes = slices.DeleteFunc(f.mealTypes, func(mealType app.MealType) bool {
		if mealType.ID == id {
			moved = mealType.MealCount
		}
		return mealType.ID == id
	})
	for i := range f.mealTypes {
		if reassignTo != nil && f.mealTypes[i].ID == *reassignTo {
			f.mealTypes[i].MealCount += moved
		}
	}
	return nil
}

func serve(t *testing.T, mealTypes ...app.MealType) humatest.TestAPI {
	t.Helper()
	_, testAPI := humatest.New(t)
	store := &fakeMealTypeStore{mealTypes: mealTypes}
	api.Register(testAPI,
		app.NewMealTypes(store),
		app.NewRecipes(&fakeRecipeStore{}, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare),
		app.NewPlans(&fakePlanStore{}, store, noTransactions{}, nil, strings.Compare, time.Now))
	return testAPI
}

// problem is the part of an RFC 9457 body the contract promises.
type problem struct {
	Status int `json:"status"`
	Errors []struct {
		Location string `json:"location"`
		Message  string `json:"message"`
	} `json:"errors"`
}

func readProblem(t *testing.T, body []byte) problem {
	t.Helper()
	var got problem
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("body %s: %v", body, err)
	}
	return got
}

func TestListingMealTypesAnswersWithTheContractsShape(t *testing.T) {
	response := serve(t, app.MealType{ID: 3, Name: "Lunch", MealCount: 2}).Get("/meal-types")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	want := `[{"id":3,"name":"Lunch","mealCount":2}]` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestAddingAMealTypeAnswersCreatedWithTheNewEntry(t *testing.T) {
	response := serve(t).Post("/meal-types", map[string]any{"name": "Brunch"})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	want := `{"id":7,"name":"Brunch","mealCount":0}` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestATakenNameIsAConflictAtTheName(t *testing.T) {
	testAPI := serve(t, app.MealType{ID: 3, Name: "Lunch"}, app.MealType{ID: 4, Name: "Dinner"})

	assertNameProblem(t, testAPI.Post("/meal-types", map[string]any{"name": "LUNCH"}), http.StatusConflict, app.ErrMealTypeNameTaken)
	assertNameProblem(t, testAPI.Patch("/meal-types/4", map[string]any{"name": "lunch"}), http.StatusConflict, app.ErrMealTypeNameTaken)
}

func TestABlankNameIsAValidationProblemAtTheName(t *testing.T) {
	testAPI := serve(t, app.MealType{ID: 3, Name: "Lunch"})

	assertNameProblem(t, testAPI.Post("/meal-types", map[string]any{"name": "  "}), http.StatusUnprocessableEntity, app.ErrMealTypeNameEmpty)
	assertNameProblem(t, testAPI.Patch("/meal-types/3", map[string]any{"name": ""}), http.StatusUnprocessableEntity, app.ErrMealTypeNameEmpty)
}

func assertNameProblem(t *testing.T, response *httptest.ResponseRecorder, status int, want error) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d: %s", response.Code, status, response.Body)
	}
	got := readProblem(t, response.Body.Bytes())
	if len(got.Errors) != 1 || got.Errors[0].Location != "name" || got.Errors[0].Message != want.Error() {
		t.Errorf("errors = %+v, want one at name saying %q", got.Errors, want)
	}
}

func TestRenamingAMealTypeAnswersWithTheRenamedEntry(t *testing.T) {
	response := serve(t, app.MealType{ID: 3, Name: "Lunch", MealCount: 2}).
		Patch("/meal-types/3", map[string]any{"name": "Midday meal"})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	want := `{"id":3,"name":"Midday meal","mealCount":2}` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestRenamingAnUnknownMealTypeAnswersNotFound(t *testing.T) {
	response := serve(t).Patch("/meal-types/9", map[string]any{"name": "Brunch"})

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", response.Code, response.Body)
	}
	if got := readProblem(t, response.Body.Bytes()); got.Status != http.StatusNotFound {
		t.Errorf("problem status = %d, want 404", got.Status)
	}
}

func TestDeletingAnUnusedMealTypeAnswersNoContent(t *testing.T) {
	testAPI := serve(t, app.MealType{ID: 1, Name: "Lunch"}, app.MealType{ID: 2, Name: "Dinner"})

	response := testAPI.Delete("/meal-types/1")

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", response.Code, response.Body)
	}
	want := `[{"id":2,"name":"Dinner","mealCount":0}]`
	if got := strings.TrimSpace(testAPI.Get("/meal-types").Body.String()); got != want {
		t.Errorf("list = %s, want %s", got, want)
	}
}

func TestDeletingAUsedMealTypeWithoutATargetAnswersConflictWithItsMealCount(t *testing.T) {
	response := serve(t, app.MealType{ID: 1, Name: "Lunch", MealCount: 3}, app.MealType{ID: 2, Name: "Dinner"}).
		Delete("/meal-types/1")

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", response.Code, response.Body)
	}
	var got struct {
		Status    int    `json:"status"`
		Detail    string `json:"detail"`
		MealCount int    `json:"mealCount"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %s: %v", response.Body, err)
	}
	if got.Status != http.StatusConflict || got.MealCount != 3 || got.Detail != "this meal type is still used by 3 meals" {
		t.Errorf("body = %s, want a 409 problem with mealCount 3", response.Body)
	}
}

func TestDeletingAUsedMealTypeMovesItsMealsToTheTarget(t *testing.T) {
	testAPI := serve(t, app.MealType{ID: 1, Name: "Lunch", MealCount: 3}, app.MealType{ID: 2, Name: "Dinner", MealCount: 1})

	response := testAPI.Delete("/meal-types/1?reassignTo=2")

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", response.Code, response.Body)
	}
	want := `[{"id":2,"name":"Dinner","mealCount":4}]`
	if got := strings.TrimSpace(testAPI.Get("/meal-types").Body.String()); got != want {
		t.Errorf("list = %s, want %s", got, want)
	}
}

func TestDeletingAMealTypeAnswers422ToATargetItCantMoveTo(t *testing.T) {
	for _, target := range []string{"1", "9", "0"} {
		t.Run(target, func(t *testing.T) {
			testAPI := serve(t, app.MealType{ID: 1, Name: "Lunch", MealCount: 3}, app.MealType{ID: 2, Name: "Dinner"})

			response := testAPI.Delete("/meal-types/1?reassignTo=" + target)

			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
			}
			got := readProblem(t, response.Body.Bytes())
			if len(got.Errors) != 1 || got.Errors[0].Location != "reassignTo" ||
				got.Errors[0].Message != app.ErrMealTypeReassignInvalid.Error() {
				t.Errorf("errors = %+v, want one at reassignTo", got.Errors)
			}
		})
	}
}

func TestDeletingTheLastMealTypeAnswersConflictWhateverTheTarget(t *testing.T) {
	for _, path := range []string{"/meal-types/1", "/meal-types/1?reassignTo=1", "/meal-types/1?reassignTo=9"} {
		for _, count := range []int{0, 3} {
			t.Run(fmt.Sprintf("%s with %d meals", path, count), func(t *testing.T) {
				testAPI := serve(t, app.MealType{ID: 1, Name: "Lunch", MealCount: count})

				response := testAPI.Delete(path)

				if response.Code != http.StatusConflict {
					t.Fatalf("status = %d, want 409: %s", response.Code, response.Body)
				}
				var got map[string]any
				if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
					t.Fatalf("body %s: %v", response.Body, err)
				}
				if got["detail"] != "the last meal type can't be deleted" {
					t.Errorf("detail = %v, want it to say why", got["detail"])
				}
				if _, ok := got["mealCount"]; ok {
					t.Errorf("body = %s, want no mealCount, which isn't what's in the way", response.Body)
				}
			})
		}
	}
}

func TestDeletingAnUnknownMealTypeAnswersNotFound(t *testing.T) {
	response := serve(t).Delete("/meal-types/9")

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", response.Code, response.Body)
	}
}

func TestReorderingMealTypesAnswersWithTheNewList(t *testing.T) {
	testAPI := serve(t, app.MealType{ID: 1, Name: "Lunch", MealCount: 2}, app.MealType{ID: 2, Name: "Dinner"})

	response := testAPI.Put("/meal-types/order", map[string]any{"ids": []int64{2, 1}})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	want := `[{"id":2,"name":"Dinner","mealCount":0},{"id":1,"name":"Lunch","mealCount":2}]`
	if got := strings.TrimSpace(response.Body.String()); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestReorderingMealTypesAnswers422ToIDsThatArentWholeNumbers(t *testing.T) {
	tests := map[string]any{
		"a name":     []string{"Lunch"},
		"a fraction": []float64{1.5},
		"a string":   "1,2",
		"null":       nil,
	}
	for name, ids := range tests {
		t.Run(name, func(t *testing.T) {
			testAPI := serve(t, app.MealType{ID: 1, Name: "Lunch"}, app.MealType{ID: 2, Name: "Dinner"})

			response := testAPI.Put("/meal-types/order", map[string]any{"ids": ids})

			if response.Code != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422: %s", response.Code, response.Body)
			}
		})
	}
}

func TestReorderingMealTypesAnswers422ToAnOrderThatIsntComplete(t *testing.T) {
	tests := map[string]map[string]any{
		"a type left out": {"ids": []int64{1}},
		"a repeat":        {"ids": []int64{1, 1}},
		"no ids at all":   {},
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			testAPI := serve(t, app.MealType{ID: 1, Name: "Lunch"}, app.MealType{ID: 2, Name: "Dinner"})

			response := testAPI.Put("/meal-types/order", body)

			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", response.Code, response.Body)
			}
			got := readProblem(t, response.Body.Bytes())
			if len(got.Errors) != 1 || got.Errors[0].Location != "ids" ||
				got.Errors[0].Message != app.ErrMealTypeOrderInvalid.Error() {
				t.Errorf("errors = %+v, want one for ids", got.Errors)
			}
		})
	}
}
