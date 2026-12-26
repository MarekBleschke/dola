package app_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// fakeRecipeBookStore keeps books in memory, in the order they were made.
type fakeRecipeBookStore struct {
	books  []app.RecipeBookSummary
	lastID domain.RecipeBookID
	// library is every recipe there is, and filed what each book holds.
	library []domain.RecipeID
	filed   map[domain.RecipeBookID][]domain.RecipeID
	// groups is every variant group there is, and filedGroups those each book
	// holds.
	groups      []domain.VariantGroupID
	filedGroups map[domain.RecipeBookID][]domain.VariantGroupID
}

func (f *fakeRecipeBookStore) ListRecipeBooks(context.Context) ([]app.RecipeBookSummary, error) {
	return append([]app.RecipeBookSummary{}, f.books...), nil
}

func (f *fakeRecipeBookStore) CreateRecipeBook(_ context.Context, name string) (domain.RecipeBook, error) {
	f.lastID++
	book := domain.RecipeBook{ID: f.lastID, Name: name}
	f.books = append(f.books, app.RecipeBookSummary{RecipeBook: book})
	return book, nil
}

func (f *fakeRecipeBookStore) RenameRecipeBook(_ context.Context, id domain.RecipeBookID, name string) error {
	for i := range f.books {
		if f.books[i].ID == id {
			f.books[i].Name = name
			return nil
		}
	}
	return app.ErrRecipeBookNotFound
}

func (f *fakeRecipeBookStore) DeleteRecipeBook(_ context.Context, id domain.RecipeBookID) error {
	for i := range f.books {
		if f.books[i].ID == id {
			f.books = slices.Delete(f.books, i, i+1)
			return nil
		}
	}
	return app.ErrRecipeBookNotFound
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

// newRecipeBooks has no books yet, over a library of recipes 1 and 2 and
// variant groups 7 and 8.
func newRecipeBooks() *app.RecipeBooks {
	return app.NewRecipeBooks(&fakeRecipeBookStore{
		library: []domain.RecipeID{1, 2},
		filed:   map[domain.RecipeBookID][]domain.RecipeID{},

		groups:      []domain.VariantGroupID{7, 8},
		filedGroups: map[domain.RecipeBookID][]domain.VariantGroupID{},
	}, strings.Compare)
}

func createBook(t *testing.T, books *app.RecipeBooks, name string) domain.RecipeBook {
	t.Helper()
	book, err := books.Create(context.Background(), name)
	if err != nil {
		t.Fatalf("creating %q: %v", name, err)
	}
	return book
}

func bookNames(t *testing.T, books *app.RecipeBooks) []string {
	t.Helper()
	list, err := books.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, book := range list {
		names = append(names, book.Name)
	}
	return names
}

func TestACreatedRecipeBookIsListedByNameAndEmpty(t *testing.T) {
	books := newRecipeBooks()

	created := createBook(t, books, "  Weeknight dinners ")
	createBook(t, books, "Freezer meals")

	if created.Name != "Weeknight dinners" {
		t.Errorf("created name = %q, want it trimmed", created.Name)
	}
	if got, want := bookNames(t, books), []string{"Freezer meals", "Weeknight dinners"}; !slices.Equal(got, want) {
		t.Errorf("books = %q, want %q", got, want)
	}
	list, _ := books.List(context.Background())
	if list[0].RecipeCount != 0 {
		t.Errorf("recipe count = %d, want 0", list[0].RecipeCount)
	}
}

func TestARecipeBookNeedsAName(t *testing.T) {
	books := newRecipeBooks()

	_, err := books.Create(context.Background(), "   ")

	if !errors.Is(err, app.ErrRecipeBookNameEmpty) {
		t.Fatalf("Create = %v, want ErrRecipeBookNameEmpty", err)
	}
	if got := bookNames(t, books); len(got) != 0 {
		t.Errorf("books = %q, want none", got)
	}
}

func TestRecipeBookNamesAreUniqueIgnoringCase(t *testing.T) {
	books := newRecipeBooks()
	createBook(t, books, "Łatwe śniadania")

	_, err := books.Create(context.Background(), " łATWE ŚNIADANIA")

	if !errors.Is(err, app.ErrRecipeBookNameTaken) {
		t.Fatalf("Create = %v, want ErrRecipeBookNameTaken", err)
	}
}

func TestRenamingARecipeBookFollowsTheNameRules(t *testing.T) {
	ctx := context.Background()
	books := newRecipeBooks()
	dinners := createBook(t, books, "Dinners")
	soups := createBook(t, books, "Żurki")

	renamed, err := books.Rename(ctx, dinners.ID, " DINNERS ")
	if err != nil {
		t.Fatalf("renaming to its own name in other case: %v", err)
	}
	if renamed != (domain.RecipeBook{ID: dinners.ID, Name: "DINNERS"}) {
		t.Errorf("renamed = %+v", renamed)
	}
	if _, err := books.Rename(ctx, dinners.ID, "żURKI"); !errors.Is(err, app.ErrRecipeBookNameTaken) {
		t.Errorf("renaming to another book's name = %v, want ErrRecipeBookNameTaken", err)
	}
	if _, err := books.Rename(ctx, soups.ID, " "); !errors.Is(err, app.ErrRecipeBookNameEmpty) {
		t.Errorf("renaming to a blank name = %v, want ErrRecipeBookNameEmpty", err)
	}
	if _, err := books.Rename(ctx, 404, "Pasta"); !errors.Is(err, app.ErrRecipeBookNotFound) {
		t.Errorf("renaming an unknown book = %v, want ErrRecipeBookNotFound", err)
	}
	if got, want := bookNames(t, books), []string{"DINNERS", "Żurki"}; !slices.Equal(got, want) {
		t.Errorf("books = %q, want %q", got, want)
	}
}

func TestADeletedRecipeBookIsGoneAndItsNameIsFree(t *testing.T) {
	ctx := context.Background()
	books := newRecipeBooks()
	dinners := createBook(t, books, "Dinners")
	createBook(t, books, "Soups")

	if err := books.Delete(ctx, dinners.ID); err != nil {
		t.Fatal(err)
	}

	if got, want := bookNames(t, books), []string{"Soups"}; !slices.Equal(got, want) {
		t.Errorf("books = %q, want %q", got, want)
	}
	if err := books.Delete(ctx, dinners.ID); !errors.Is(err, app.ErrRecipeBookNotFound) {
		t.Errorf("deleting it again = %v, want ErrRecipeBookNotFound", err)
	}
	createBook(t, books, "dinners")
}

func expectRecipes(t *testing.T, books *app.RecipeBooks, book domain.RecipeBook, want ...domain.RecipeID) {
	t.Helper()
	got, err := books.Get(context.Background(), book.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RecipeBook != book || !slices.Equal(got.Recipes, want) {
		t.Errorf("book = %+v, want %+v holding recipes %v", got, book, want)
	}
}

func TestARecipeIsFiledInABookOnceAndTakenOutOfThatBookOnly(t *testing.T) {
	ctx := context.Background()
	books := newRecipeBooks()
	dinners, freezer := createBook(t, books, "Dinners"), createBook(t, books, "Freezer")
	for _, filing := range []struct {
		book   domain.RecipeBookID
		recipe domain.RecipeID
	}{{dinners.ID, 1}, {dinners.ID, 1}, {dinners.ID, 2}, {freezer.ID, 1}} {
		if err := books.AddRecipe(ctx, filing.book, filing.recipe); err != nil {
			t.Fatal(err)
		}
	}
	expectRecipes(t, books, dinners, 1, 2)

	if err := books.RemoveRecipe(ctx, dinners.ID, 1); err != nil {
		t.Fatal(err)
	}

	expectRecipes(t, books, dinners, 2)
	expectRecipes(t, books, freezer, 1)
}

func TestFilingRefusesAnUnknownBookOrRecipe(t *testing.T) {
	ctx := context.Background()
	books := newRecipeBooks()
	dinners := createBook(t, books, "Dinners")

	if _, err := books.Get(ctx, 404); !errors.Is(err, app.ErrRecipeBookNotFound) {
		t.Errorf("Get = %v, want ErrRecipeBookNotFound", err)
	}
	if err := books.AddRecipe(ctx, 404, 1); !errors.Is(err, app.ErrRecipeBookNotFound) {
		t.Errorf("AddRecipe to an unknown book = %v, want ErrRecipeBookNotFound", err)
	}
	if err := books.AddRecipe(ctx, dinners.ID, 404); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Errorf("AddRecipe of an unknown recipe = %v, want ErrRecipeNotFound", err)
	}
	if err := books.RemoveRecipe(ctx, 404, 1); !errors.Is(err, app.ErrRecipeBookNotFound) {
		t.Errorf("RemoveRecipe from an unknown book = %v, want ErrRecipeBookNotFound", err)
	}
	if err := books.RemoveRecipe(ctx, dinners.ID, 404); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Errorf("RemoveRecipe of an unknown recipe = %v, want ErrRecipeNotFound", err)
	}
}

func expectGroups(t *testing.T, books *app.RecipeBooks, book domain.RecipeBook, want ...domain.VariantGroupID) {
	t.Helper()
	got, err := books.Get(context.Background(), book.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RecipeBook != book || !slices.Equal(got.Groups, want) {
		t.Errorf("book = %+v, want %+v holding variant groups %v", got, book, want)
	}
}

func TestAVariantGroupIsFiledInABookOnceAndTakenOutOfThatBookOnly(t *testing.T) {
	ctx := context.Background()
	books := newRecipeBooks()
	dinners, freezer := createBook(t, books, "Dinners"), createBook(t, books, "Freezer")
	if err := books.AddRecipe(ctx, dinners.ID, 1); err != nil {
		t.Fatal(err)
	}
	for _, filing := range []struct {
		book  domain.RecipeBookID
		group domain.VariantGroupID
	}{{dinners.ID, 7}, {dinners.ID, 7}, {dinners.ID, 8}, {freezer.ID, 7}} {
		if err := books.AddVariantGroup(ctx, filing.book, filing.group); err != nil {
			t.Fatal(err)
		}
	}
	expectGroups(t, books, dinners, 7, 8)

	if err := books.RemoveVariantGroup(ctx, dinners.ID, 7); err != nil {
		t.Fatal(err)
	}

	expectGroups(t, books, dinners, 8)
	expectGroups(t, books, freezer, 7)
	expectRecipes(t, books, dinners, 1)
}

func TestFilingAGroupRefusesAnUnknownBookOrGroup(t *testing.T) {
	ctx := context.Background()
	books := newRecipeBooks()
	dinners := createBook(t, books, "Dinners")

	for name, change := range map[string]func(context.Context, domain.RecipeBookID, domain.VariantGroupID) error{
		"adding": books.AddVariantGroup, "removing": books.RemoveVariantGroup,
	} {
		if err := change(ctx, 404, 7); !errors.Is(err, app.ErrRecipeBookNotFound) {
			t.Errorf("%s with an unknown book = %v, want ErrRecipeBookNotFound", name, err)
		}
		if err := change(ctx, dinners.ID, 404); !errors.Is(err, app.ErrVariantGroupNotFound) {
			t.Errorf("%s an unknown group = %v, want ErrVariantGroupNotFound", name, err)
		}
	}
}
