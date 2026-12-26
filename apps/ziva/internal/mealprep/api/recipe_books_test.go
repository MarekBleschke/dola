package api_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// fakeRecipeBookStore keeps books in memory, in the order they were made.
type fakeRecipeBookStore struct {
	books []app.RecipeBookSummary
	// library is every recipe there is, and filed what each book holds.
	library []domain.RecipeID
	filed   map[domain.RecipeBookID][]domain.RecipeID
	// groups is every variant group there is, and filedGroups those each book
	// holds.
	groups      []domain.VariantGroupID
	filedGroups map[domain.RecipeBookID][]domain.VariantGroupID
}

func (f *fakeRecipeBookStore) index(id domain.RecipeBookID) int {
	return slices.IndexFunc(f.books, func(book app.RecipeBookSummary) bool { return book.ID == id })
}

func (f *fakeRecipeBookStore) ListRecipeBooks(context.Context) ([]app.RecipeBookSummary, error) {
	return slices.Clone(f.books), nil
}

func (f *fakeRecipeBookStore) CreateRecipeBook(_ context.Context, name string) (domain.RecipeBook, error) {
	book := domain.RecipeBook{ID: 5, Name: name}
	f.books = append(f.books, app.RecipeBookSummary{RecipeBook: book})
	return book, nil
}

func (f *fakeRecipeBookStore) RenameRecipeBook(_ context.Context, id domain.RecipeBookID, name string) error {
	i := f.index(id)
	if i < 0 {
		return app.ErrRecipeBookNotFound
	}
	f.books[i].Name = name
	return nil
}

func (f *fakeRecipeBookStore) DeleteRecipeBook(_ context.Context, id domain.RecipeBookID) error {
	i := f.index(id)
	if i < 0 {
		return app.ErrRecipeBookNotFound
	}
	f.books = slices.Delete(f.books, i, i+1)
	return nil
}

func (f *fakeRecipeBookStore) RecipeBook(_ context.Context, id domain.RecipeBookID) (app.RecipeBookDocument, error) {
	for _, book := range f.books {
		if book.ID == id {
			return app.RecipeBookDocument{RecipeBook: book.RecipeBook, Recipes: append([]domain.RecipeID{}, f.filed[id]...), Groups: append([]domain.VariantGroupID{}, f.filedGroups[id]...)}, nil
		}
	}
	return app.RecipeBookDocument{}, app.ErrRecipeBookNotFound
}

func (f *fakeRecipeBookStore) AddRecipeToBook(ctx context.Context, id domain.RecipeBookID, recipe domain.RecipeID) error {
	if err := f.RemoveRecipeFromBook(ctx, id, recipe); err != nil {
		return err
	}
	f.filed[id] = append(f.filed[id], recipe)
	return nil
}

func (f *fakeRecipeBookStore) RemoveRecipeFromBook(ctx context.Context, id domain.RecipeBookID, recipe domain.RecipeID) error {
	if _, err := f.RecipeBook(ctx, id); err != nil {
		return err
	}
	if !slices.Contains(f.library, recipe) {
		return app.ErrRecipeNotFound
	}
	f.filed[id] = slices.DeleteFunc(f.filed[id], func(filed domain.RecipeID) bool { return filed == recipe })
	return nil
}

func (f *fakeRecipeBookStore) AddVariantGroupToBook(ctx context.Context, id domain.RecipeBookID, group domain.VariantGroupID) error {
	if err := f.RemoveVariantGroupFromBook(ctx, id, group); err != nil {
		return err
	}
	f.filedGroups[id] = append(f.filedGroups[id], group)
	return nil
}

func (f *fakeRecipeBookStore) RemoveVariantGroupFromBook(ctx context.Context, id domain.RecipeBookID, group domain.VariantGroupID) error {
	if _, err := f.RecipeBook(ctx, id); err != nil {
		return err
	}
	if !slices.Contains(f.groups, group) {
		return app.ErrVariantGroupNotFound
	}
	f.filedGroups[id] = slices.DeleteFunc(f.filedGroups[id], func(filed domain.VariantGroupID) bool { return filed == group })
	return nil
}

// serveRecipeBooks serves Soups (3), holding recipes 1 and 2 and variant group
// 7, and Dinners (4), holding nothing, over a library of recipes 1 to 3 and
// groups 7 and 8.
func serveRecipeBooks(t *testing.T) humatest.TestAPI {
	t.Helper()
	_, testAPI := humatest.New(t)
	api.RegisterRecipeBooks(testAPI, app.NewRecipeBooks(&fakeRecipeBookStore{books: []app.RecipeBookSummary{
		{RecipeBook: domain.RecipeBook{ID: 3, Name: "Soups"}, RecipeCount: 2, Recipes: []domain.RecipeID{1, 2}, Groups: []domain.VariantGroupID{7}},
		{RecipeBook: domain.RecipeBook{ID: 4, Name: "Dinners"}},
	}, library: []domain.RecipeID{1, 2, 3}, filed: map[domain.RecipeBookID][]domain.RecipeID{3: {1, 2}},
		groups: []domain.VariantGroupID{7, 8}, filedGroups: map[domain.RecipeBookID][]domain.VariantGroupID{3: {7}}}, strings.Compare))
	return testAPI
}

func TestListingRecipeBooksAnswersByNameWithTheirCountsAndContents(t *testing.T) {
	response := serveRecipeBooks(t).Get("/recipe-books")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	want := `[{"id":4,"name":"Dinners","recipeCount":0,"recipeIds":[],"variantGroupIds":[]},{"id":3,"name":"Soups","recipeCount":2,"recipeIds":[1,2],"variantGroupIds":[7]}]` + "\n"
	if got := response.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestCreatingARecipeBookAnswersCreatedWithTheBook(t *testing.T) {
	response := serveRecipeBooks(t).Post("/recipe-books", map[string]any{"name": " Freezer meals "})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"id":5,"name":"Freezer meals"}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestRenamingARecipeBookAnswersWithTheRenamedBook(t *testing.T) {
	response := serveRecipeBooks(t).Patch("/recipe-books/3", map[string]any{"name": "Winter soups"})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got, want := response.Body.String(), `{"id":3,"name":"Winter soups"}`+"\n"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestDeletingARecipeBookTakesItOffTheList(t *testing.T) {
	testAPI := serveRecipeBooks(t)

	response := testAPI.Delete("/recipe-books/3")

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", response.Code, response.Body)
	}
	if got, want := testAPI.Get("/recipe-books").Body.String(), `[{"id":4,"name":"Dinners","recipeCount":0,"recipeIds":[],"variantGroupIds":[]}]`+"\n"; got != want {
		t.Errorf("books = %s, want %s", got, want)
	}
}

func TestReadingARecipeBookAnswersWithItsRecipesAndVariantGroups(t *testing.T) {
	testAPI := serveRecipeBooks(t)

	for path, want := range map[string]string{
		"/recipe-books/3": `{"id":3,"name":"Soups","recipeIds":[1,2],"variantGroupIds":[7]}`,
		"/recipe-books/4": `{"id":4,"name":"Dinners","recipeIds":[],"variantGroupIds":[]}`,
	} {
		response := testAPI.Get(path)
		if response.Code != http.StatusOK || response.Body.String() != want+"\n" {
			t.Errorf("%s = %d %s, want 200 %s", path, response.Code, response.Body, want)
		}
	}
}

func TestFilingARecipeAndTakingItOutCanEachBeRepeated(t *testing.T) {
	testAPI := serveRecipeBooks(t)

	for _, tt := range []struct{ method, want string }{
		{http.MethodPut, `{"id":3,"name":"Soups","recipeIds":[1,2,3],"variantGroupIds":[7]}`},
		{http.MethodDelete, `{"id":3,"name":"Soups","recipeIds":[1,2],"variantGroupIds":[7]}`},
	} {
		for range 2 {
			if response := testAPI.Do(tt.method, "/recipe-books/3/recipes/3"); response.Code != http.StatusNoContent {
				t.Fatalf("%s = %d, want 204: %s", tt.method, response.Code, response.Body)
			}
			if got := testAPI.Get("/recipe-books/3").Body.String(); got != tt.want+"\n" {
				t.Errorf("after %s the book = %s, want %s", tt.method, got, tt.want)
			}
		}
	}
}

func TestFilingAVariantGroupAndTakingItOutCanEachBeRepeated(t *testing.T) {
	testAPI := serveRecipeBooks(t)

	for _, tt := range []struct{ method, want string }{
		{http.MethodPut, `{"id":3,"name":"Soups","recipeIds":[1,2],"variantGroupIds":[7,8]}`},
		{http.MethodDelete, `{"id":3,"name":"Soups","recipeIds":[1,2],"variantGroupIds":[7]}`},
	} {
		for range 2 {
			if response := testAPI.Do(tt.method, "/recipe-books/3/variant-groups/8"); response.Code != http.StatusNoContent {
				t.Fatalf("%s = %d, want 204: %s", tt.method, response.Code, response.Body)
			}
			if got := testAPI.Get("/recipe-books/3").Body.String(); got != tt.want+"\n" {
				t.Errorf("after %s the book = %s, want %s", tt.method, got, tt.want)
			}
		}
	}
}

func TestRecipeBookRefusalsAnswerWithTheirStatusAndReason(t *testing.T) {
	testAPI := serveRecipeBooks(t)
	named := func(name string) map[string]any { return map[string]any{"name": name} }
	const taken = "There is already a recipe book with that name."
	const unknown = "There is no such recipe book."
	const unknownRecipe = "There is no such recipe."
	const unknownGroup = "There is no such variant group."
	tests := []struct {
		name         string
		method, path string
		body         map[string]any
		status       int
		reason       string
	}{
		{"renaming an unknown book", http.MethodPatch, "/recipe-books/9", named("Pasta"), http.StatusNotFound, unknown},
		{"deleting an unknown book", http.MethodDelete, "/recipe-books/9", nil, http.StatusNotFound, unknown},
		{"reading an unknown book", http.MethodGet, "/recipe-books/9", nil, http.StatusNotFound, unknown},
		{"filing in an unknown book", http.MethodPut, "/recipe-books/9/recipes/1", nil, http.StatusNotFound, unknown},
		{"filing an unknown recipe", http.MethodPut, "/recipe-books/3/recipes/9", nil, http.StatusNotFound, unknownRecipe},
		{"removing from an unknown book", http.MethodDelete, "/recipe-books/9/recipes/1", nil, http.StatusNotFound, unknown},
		{"removing an unknown recipe", http.MethodDelete, "/recipe-books/3/recipes/9", nil, http.StatusNotFound, unknownRecipe},
		{"filing a group in an unknown book", http.MethodPut, "/recipe-books/9/variant-groups/7", nil, http.StatusNotFound, unknown},
		{"filing an unknown group", http.MethodPut, "/recipe-books/3/variant-groups/9", nil, http.StatusNotFound, unknownGroup},
		{"removing a group from an unknown book", http.MethodDelete, "/recipe-books/9/variant-groups/7", nil, http.StatusNotFound, unknown},
		{"removing an unknown group", http.MethodDelete, "/recipe-books/3/variant-groups/9", nil, http.StatusNotFound, unknownGroup},
		{"creating a taken name", http.MethodPost, "/recipe-books", named("SOUPS"), http.StatusConflict, taken},
		{"renaming to a taken name", http.MethodPatch, "/recipe-books/4", named("soups"), http.StatusConflict, taken},
		{"creating a blank name", http.MethodPost, "/recipe-books", named("  "), http.StatusUnprocessableEntity, "Enter a book name."},
		{"renaming to a blank name", http.MethodPatch, "/recipe-books/4", named(""), http.StatusUnprocessableEntity, "Enter a book name."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []any{}
			if tt.body != nil {
				args = append(args, tt.body)
			}
			response := testAPI.Do(tt.method, tt.path, args...)
			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
			if got := response.Body.String(); !strings.Contains(got, tt.reason) {
				t.Errorf("body = %s, want %q in it", got, tt.reason)
			}
		})
	}
}
