package store_test

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

var _ app.RecipeBookStore = (*store.RecipeBooks)(nil)

func makeBook(t *testing.T, books *store.RecipeBooks, name string) domain.RecipeBook {
	t.Helper()
	book, err := books.CreateRecipeBook(context.Background(), name)
	if err != nil {
		t.Fatalf("creating %q: %v", name, err)
	}
	return book
}

func TestRecipeBooksAreStoredRenamedAndDeleted(t *testing.T) {
	ctx := context.Background()
	books := store.NewRecipeBooks(open(t))
	if list, err := books.ListRecipeBooks(ctx); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("books at first = %#v, %v, want an empty list", list, err)
	}
	dinners := makeBook(t, books, "Dinners")
	freezer := makeBook(t, books, "Freezer")
	soups := makeBook(t, books, "Soups")

	if err := books.RenameRecipeBook(ctx, freezer.ID, "Freezer meals"); err != nil {
		t.Fatal(err)
	}
	if err := books.DeleteRecipeBook(ctx, soups.ID); err != nil {
		t.Fatal(err)
	}

	got, err := books.ListRecipeBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(got, func(a, b app.RecipeBookSummary) int { return int(a.ID - b.ID) })
	want := []app.RecipeBookSummary{
		{RecipeBook: dinners, Recipes: []domain.RecipeID{}, Groups: []domain.VariantGroupID{}},
		{RecipeBook: domain.RecipeBook{ID: freezer.ID, Name: "Freezer meals"}, Recipes: []domain.RecipeID{}, Groups: []domain.VariantGroupID{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("books = %+v, want %+v", got, want)
	}
}

func TestAnUnknownRecipeBookCannotBeRenamedOrDeleted(t *testing.T) {
	ctx := context.Background()
	books := store.NewRecipeBooks(open(t))

	if err := books.RenameRecipeBook(ctx, 404, "Pasta"); !errors.Is(err, app.ErrRecipeBookNotFound) {
		t.Errorf("renaming = %v, want ErrRecipeBookNotFound", err)
	}
	if err := books.DeleteRecipeBook(ctx, 404); !errors.Is(err, app.ErrRecipeBookNotFound) {
		t.Errorf("deleting = %v, want ErrRecipeBookNotFound", err)
	}
}

func TestTheDatabaseRefusesARecipeBookNameTakenIgnoringCase(t *testing.T) {
	ctx := context.Background()
	books := store.NewRecipeBooks(open(t))
	makeBook(t, books, "Dinners")
	soups := makeBook(t, books, "Soups")

	if _, err := books.CreateRecipeBook(ctx, "DINNERS"); !errors.Is(err, app.ErrRecipeBookNameTaken) {
		t.Errorf("creating = %v, want ErrRecipeBookNameTaken", err)
	}
	if err := books.RenameRecipeBook(ctx, soups.ID, "dinners"); !errors.Is(err, app.ErrRecipeBookNameTaken) {
		t.Errorf("renaming = %v, want ErrRecipeBookNameTaken", err)
	}
}

func TestADeletedRecipeBooksIDIsNotUsedAgain(t *testing.T) {
	books := store.NewRecipeBooks(open(t))
	deleted := makeBook(t, books, "Dinners")
	if err := books.DeleteRecipeBook(context.Background(), deleted.ID); err != nil {
		t.Fatal(err)
	}

	if next := makeBook(t, books, "Soups"); next.ID == deleted.ID {
		t.Errorf("the next book took the deleted book's id %d, so an old address would open it", next.ID)
	}
}

// makeRecipe stores a recipe named name, in group unless it's nil.
func makeRecipe(t *testing.T, db *sql.DB, name string, group *domain.VariantGroup) domain.RecipeID {
	t.Helper()
	recipe := lentilSoup()
	recipe.Name = name
	recipe.VariantGroup = group
	saved, err := store.NewRecipes(db).CreateRecipe(context.Background(), recipe)
	if err != nil {
		t.Fatalf("creating %q: %v", name, err)
	}
	return saved.ID
}

func file(t *testing.T, books *store.RecipeBooks, book domain.RecipeBook, recipes ...domain.RecipeID) {
	t.Helper()
	for _, recipe := range recipes {
		if err := books.AddRecipeToBook(context.Background(), book.ID, recipe); err != nil {
			t.Fatalf("filing recipe %d in %q: %v", recipe, book.Name, err)
		}
	}
}

// expectListed checks that the list of books has book, holding the same as when
// it is read by itself, and counts its recipes.
func expectListed(t *testing.T, books *store.RecipeBooks, book app.RecipeBookDocument, count int) {
	t.Helper()
	list, err := books.ListRecipeBooks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := app.RecipeBookSummary{RecipeBook: book.RecipeBook, RecipeCount: count, Recipes: book.Recipes, Groups: book.Groups}
	if !slices.ContainsFunc(list, func(listed app.RecipeBookSummary) bool { return reflect.DeepEqual(listed, want) }) {
		t.Errorf("books = %+v, want %+v among them", list, want)
	}
}

// expectFiled checks what a book holds, and that the list of books counts it.
func expectFiled(t *testing.T, books *store.RecipeBooks, book domain.RecipeBook, want ...domain.RecipeID) {
	t.Helper()
	ctx := context.Background()
	got, err := books.RecipeBook(ctx, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RecipeBook != book || got.Recipes == nil || !slices.Equal(got.Recipes, want) {
		t.Errorf("book = %#v, want %+v holding recipes %v", got, book, want)
	}
	expectListed(t, books, got, len(want))
}

func TestARecipeCanBeInSeveralBooksAndLeavesOneAtATime(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, freezer := makeBook(t, books, "Dinners"), makeBook(t, books, "Freezer")
	dal, soup := makeRecipe(t, db, "Dal", nil), makeRecipe(t, db, "Soup", nil)
	expectFiled(t, books, dinners)

	file(t, books, dinners, dal, soup, dal)
	file(t, books, freezer, dal)
	expectFiled(t, books, dinners, dal, soup)
	expectFiled(t, books, freezer, dal)

	for range 2 {
		if err := books.RemoveRecipeFromBook(ctx, dinners.ID, dal); err != nil {
			t.Fatal(err)
		}
		expectFiled(t, books, dinners, soup)
		expectFiled(t, books, freezer, dal)
	}
	if _, err := store.NewRecipes(db).Recipe(ctx, dal); err != nil {
		t.Errorf("the removed recipe = %v, want it kept", err)
	}
}

func TestFilingNamesTheBookOrRecipeThatIsUnknown(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, dal := makeBook(t, books, "Dinners"), makeRecipe(t, db, "Dal", nil)

	if _, err := books.RecipeBook(ctx, 404); !errors.Is(err, app.ErrRecipeBookNotFound) {
		t.Errorf("reading = %v, want ErrRecipeBookNotFound", err)
	}
	changes := map[string]func(context.Context, domain.RecipeBookID, domain.RecipeID) error{
		"adding": books.AddRecipeToBook, "removing": books.RemoveRecipeFromBook,
	}
	for name, change := range changes {
		if err := change(ctx, 404, dal); !errors.Is(err, app.ErrRecipeBookNotFound) {
			t.Errorf("%s with an unknown book = %v, want ErrRecipeBookNotFound", name, err)
		}
		if err := change(ctx, dinners.ID, 404); !errors.Is(err, app.ErrRecipeNotFound) {
			t.Errorf("%s an unknown recipe = %v, want ErrRecipeNotFound", name, err)
		}
	}
}

func TestDeletingARecipeTakesItOutOfEveryBook(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, freezer := makeBook(t, books, "Dinners"), makeBook(t, books, "Freezer")
	dal, soup := makeRecipe(t, db, "Dal", nil), makeRecipe(t, db, "Soup", nil)
	file(t, books, dinners, dal, soup)
	file(t, books, freezer, dal)

	if err := store.NewRecipes(db).DeleteRecipe(ctx, dal); err != nil {
		t.Fatal(err)
	}

	expectFiled(t, books, dinners, soup)
	expectFiled(t, books, freezer)
}

func TestDeletingABookKeepsItsRecipesAndTheirOtherBooks(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, freezer := makeBook(t, books, "Dinners"), makeBook(t, books, "Freezer")
	dal := makeRecipe(t, db, "Dal", nil)
	file(t, books, dinners, dal)
	file(t, books, freezer, dal)

	if err := books.DeleteRecipeBook(ctx, dinners.ID); err != nil {
		t.Fatal(err)
	}

	expectFiled(t, books, freezer, dal)
	if _, err := store.NewRecipes(db).Recipe(ctx, dal); err != nil {
		t.Errorf("the recipe = %v, want it kept", err)
	}
}

func TestDeletingAVariantGroupKeepsUngroupedVariantsFiled(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books, groups := store.NewRecipeBooks(db), store.NewVariantGroups(db)
	dinners := makeBook(t, books, "Dinners")
	var filed []domain.RecipeID
	for _, tt := range []struct {
		group string
		mode  app.GroupDeletionMode
	}{{"Lasagna", app.UngroupRecipes}, {"Curry", app.DeleteRecipes}} {
		group, err := groups.CreateVariantGroup(ctx, tt.group)
		if err != nil {
			t.Fatal(err)
		}
		variant := makeRecipe(t, db, "High-protein "+tt.group, &group)
		file(t, books, dinners, variant)
		filed = append(filed, variant)
		if err := groups.DeleteVariantGroup(ctx, group.ID, tt.mode); err != nil {
			t.Fatal(err)
		}
	}

	expectFiled(t, books, dinners, filed[0])
}

func makeGroup(t *testing.T, db *sql.DB, name string) *domain.VariantGroup {
	t.Helper()
	group, err := store.NewVariantGroups(db).CreateVariantGroup(context.Background(), name)
	if err != nil {
		t.Fatalf("creating %q: %v", name, err)
	}
	return &group
}

func fileGroups(t *testing.T, books *store.RecipeBooks, book domain.RecipeBook, groups ...*domain.VariantGroup) {
	t.Helper()
	for _, group := range groups {
		if err := books.AddVariantGroupToBook(context.Background(), book.ID, group.ID); err != nil {
			t.Fatalf("filing %q in %q: %v", group.Name, book.Name, err)
		}
	}
}

// moveToGroup saves the recipe in group, or in none for nil.
func moveToGroup(t *testing.T, db *sql.DB, id domain.RecipeID, group *domain.VariantGroup) {
	t.Helper()
	recipes := store.NewRecipes(db)
	recipe, err := recipes.Recipe(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	recipe.VariantGroup = group
	if _, err := recipes.UpdateRecipe(context.Background(), recipe.Recipe, recipe.Revision); err != nil {
		t.Fatalf("moving recipe %d: %v", id, err)
	}
}

// expectBook checks the memberships a book holds, and how many recipes the list
// of books counts in it.
func expectBook(t *testing.T, books *store.RecipeBooks, book domain.RecipeBook, recipes []domain.RecipeID, groups []domain.VariantGroupID, count int) {
	t.Helper()
	ctx := context.Background()
	got, err := books.RecipeBook(ctx, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RecipeBook != book || !slices.Equal(got.Recipes, recipes) || got.Groups == nil || !slices.Equal(got.Groups, groups) {
		t.Errorf("book = %#v, want %+v holding recipes %v and groups %v", got, book, recipes, groups)
	}
	expectListed(t, books, got, count)
}

func TestAFiledGroupCountsItsCurrentVariantsOnceEach(t *testing.T) {
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, empty := makeBook(t, books, "Dinners"), makeBook(t, books, "Empty")
	lasagna, curry, soups := makeGroup(t, db, "Lasagna"), makeGroup(t, db, "Curry"), makeGroup(t, db, "Soups")
	protein, classic := makeRecipe(t, db, "High-protein lasagna", lasagna), makeRecipe(t, db, "Classic lasagna", lasagna)
	dal := makeRecipe(t, db, "Dal", nil)
	makeRecipe(t, db, "Green curry", curry)

	file(t, books, dinners, protein, dal)
	fileGroups(t, books, dinners, lasagna, soups, lasagna)
	filed := []domain.VariantGroupID{lasagna.ID, soups.ID}
	recipes := []domain.RecipeID{protein, dal}
	expectBook(t, books, dinners, recipes, filed, 3)
	expectBook(t, books, empty, nil, []domain.VariantGroupID{}, 0)

	// Joining, moving between groups and leaving need no further filing.
	vegan := makeRecipe(t, db, "Vegan lasagna", lasagna)
	expectBook(t, books, dinners, recipes, filed, 4)
	moveToGroup(t, db, vegan, soups)
	expectBook(t, books, dinners, recipes, filed, 4)
	moveToGroup(t, db, vegan, curry)
	expectBook(t, books, dinners, recipes, filed, 3)
	moveToGroup(t, db, classic, nil)
	expectBook(t, books, dinners, recipes, filed, 2)
	moveToGroup(t, db, protein, nil)
	expectBook(t, books, dinners, recipes, filed, 2)
}

func TestABookHoldingOnlyAnEmptyGroupCountsNoRecipes(t *testing.T) {
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, lasagna := makeBook(t, books, "Dinners"), makeGroup(t, db, "Lasagna")

	fileGroups(t, books, dinners, lasagna)

	expectBook(t, books, dinners, nil, []domain.VariantGroupID{lasagna.ID}, 0)
}

func TestAVariantAndItsGroupLeaveABookSeparately(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, freezer := makeBook(t, books, "Dinners"), makeBook(t, books, "Freezer")
	lasagna := makeGroup(t, db, "Lasagna")
	protein := makeRecipe(t, db, "High-protein lasagna", lasagna)
	makeRecipe(t, db, "Classic lasagna", lasagna)
	for _, book := range []domain.RecipeBook{dinners, freezer} {
		file(t, books, book, protein)
		fileGroups(t, books, book, lasagna)
	}

	if err := books.RemoveRecipeFromBook(ctx, freezer.ID, protein); err != nil {
		t.Fatal(err)
	}
	expectBook(t, books, freezer, nil, []domain.VariantGroupID{lasagna.ID}, 2)

	for range 2 {
		if err := books.RemoveVariantGroupFromBook(ctx, dinners.ID, lasagna.ID); err != nil {
			t.Fatal(err)
		}
		expectBook(t, books, dinners, []domain.RecipeID{protein}, []domain.VariantGroupID{}, 1)
	}
	expectBook(t, books, freezer, nil, []domain.VariantGroupID{lasagna.ID}, 2)
}

func TestFilingAGroupNamesTheBookOrGroupThatIsUnknown(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, lasagna := makeBook(t, books, "Dinners"), makeGroup(t, db, "Lasagna")

	for name, change := range map[string]func(context.Context, domain.RecipeBookID, domain.VariantGroupID) error{
		"adding": books.AddVariantGroupToBook, "removing": books.RemoveVariantGroupFromBook,
	} {
		if err := change(ctx, 404, lasagna.ID); !errors.Is(err, app.ErrRecipeBookNotFound) {
			t.Errorf("%s with an unknown book = %v, want ErrRecipeBookNotFound", name, err)
		}
		if err := change(ctx, dinners.ID, 404); !errors.Is(err, app.ErrVariantGroupNotFound) {
			t.Errorf("%s an unknown group = %v, want ErrVariantGroupNotFound", name, err)
		}
	}
}

func TestDeletingAGroupTakesItOutOfEveryBook(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books, groups := store.NewRecipeBooks(db), store.NewVariantGroups(db)
	dinners, freezer := makeBook(t, books, "Dinners"), makeBook(t, books, "Freezer")
	lasagna, curry := makeGroup(t, db, "Lasagna"), makeGroup(t, db, "Curry")
	protein, green := makeRecipe(t, db, "High-protein lasagna", lasagna), makeRecipe(t, db, "Green curry", curry)
	makeRecipe(t, db, "Classic lasagna", lasagna)
	file(t, books, dinners, protein, green)
	for _, book := range []domain.RecipeBook{dinners, freezer} {
		fileGroups(t, books, book, lasagna, curry)
	}

	if err := groups.DeleteVariantGroup(ctx, lasagna.ID, app.UngroupRecipes); err != nil {
		t.Fatal(err)
	}
	expectBook(t, books, dinners, []domain.RecipeID{protein, green}, []domain.VariantGroupID{curry.ID}, 2)
	expectBook(t, books, freezer, nil, []domain.VariantGroupID{curry.ID}, 1)

	if err := groups.DeleteVariantGroup(ctx, curry.ID, app.DeleteRecipes); err != nil {
		t.Fatal(err)
	}
	expectBook(t, books, dinners, []domain.RecipeID{protein}, []domain.VariantGroupID{}, 1)
	expectBook(t, books, freezer, nil, []domain.VariantGroupID{}, 0)
}

func TestDeletingABookKeepsItsVariantGroups(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	books := store.NewRecipeBooks(db)
	dinners, freezer := makeBook(t, books, "Dinners"), makeBook(t, books, "Freezer")
	lasagna := makeGroup(t, db, "Lasagna")
	classic := makeRecipe(t, db, "Classic lasagna", lasagna)
	fileGroups(t, books, dinners, lasagna)
	fileGroups(t, books, freezer, lasagna)

	if err := books.DeleteRecipeBook(ctx, dinners.ID); err != nil {
		t.Fatal(err)
	}

	expectBook(t, books, freezer, nil, []domain.VariantGroupID{lasagna.ID}, 1)
	kept, err := store.NewRecipes(db).Recipe(ctx, classic)
	if err != nil || kept.VariantGroup == nil || *kept.VariantGroup != *lasagna {
		t.Errorf("the variant = %+v, %v, want it kept in its group", kept, err)
	}
}
