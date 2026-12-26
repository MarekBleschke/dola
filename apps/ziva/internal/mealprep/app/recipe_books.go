package app

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var (
	// ErrRecipeBookNotFound means no recipe book has that id.
	ErrRecipeBookNotFound = errors.New("recipe book not found")
	// ErrRecipeBookNameEmpty means a recipe book was given a blank name.
	ErrRecipeBookNameEmpty = errors.New("a recipe book needs a name")
	// ErrRecipeBookNameTaken means another recipe book has that name, ignoring
	// case.
	ErrRecipeBookNameTaken = errors.New("there is already a recipe book with that name")
)

// RecipeBookSummary is a recipe book as the list of books shows it.
type RecipeBookSummary struct {
	domain.RecipeBook
	// RecipeCount is how many distinct recipes the book contains, on their own
	// or through a filed variant group.
	RecipeCount int
	// Recipes and Groups are what is filed in the book, as in
	// RecipeBookDocument, never nil.
	Recipes []domain.RecipeID
	Groups  []domain.VariantGroupID
}

// RecipeBookDocument is one recipe book with its contents.
type RecipeBookDocument struct {
	domain.RecipeBook
	// Recipes are the recipes filed in the book one by one, variants included,
	// by id, never nil.
	Recipes []domain.RecipeID
	// Groups are the variant groups filed in the book whole, by id, never nil.
	// The book also contains whichever recipes these have now, each once even
	// when it is among Recipes too.
	Groups []domain.VariantGroupID
}

// RecipeBookStore is the storage port for recipe books.
type RecipeBookStore interface {
	// ListRecipeBooks returns every recipe book in no particular order, never
	// nil.
	ListRecipeBooks(ctx context.Context) ([]RecipeBookSummary, error)
	// CreateRecipeBook stores a new, empty book under a new id. It returns
	// ErrRecipeBookNameTaken if the storage itself refuses the name.
	CreateRecipeBook(ctx context.Context, name string) (domain.RecipeBook, error)
	// RenameRecipeBook changes a book's name. It returns ErrRecipeBookNotFound
	// for an unknown id and ErrRecipeBookNameTaken if the storage refuses the
	// name.
	RenameRecipeBook(ctx context.Context, id domain.RecipeBookID, name string) error
	// DeleteRecipeBook deletes the book and keeps every recipe and variant
	// group. It returns ErrRecipeBookNotFound for an unknown id.
	DeleteRecipeBook(ctx context.Context, id domain.RecipeBookID) error
	// RecipeBook returns the book with its contents, or ErrRecipeBookNotFound
	// for an unknown id.
	RecipeBook(ctx context.Context, id domain.RecipeBookID) (RecipeBookDocument, error)
	// AddRecipeToBook files the recipe in the book, changing nothing if it is
	// there already. It returns ErrRecipeBookNotFound or ErrRecipeNotFound for
	// an unknown id.
	AddRecipeToBook(ctx context.Context, id domain.RecipeBookID, recipe domain.RecipeID) error
	// RemoveRecipeFromBook undoes AddRecipeToBook, changing nothing if the
	// recipe isn't there. It refuses unknown ids the same way.
	RemoveRecipeFromBook(ctx context.Context, id domain.RecipeBookID, recipe domain.RecipeID) error
	// AddVariantGroupToBook files the whole group in the book, changing nothing
	// if it is there already. It returns ErrRecipeBookNotFound or
	// ErrVariantGroupNotFound for an unknown id.
	AddVariantGroupToBook(ctx context.Context, id domain.RecipeBookID, group domain.VariantGroupID) error
	// RemoveVariantGroupFromBook undoes AddVariantGroupToBook, changing nothing
	// if the group isn't there. It refuses unknown ids the same way.
	RemoveVariantGroupFromBook(ctx context.Context, id domain.RecipeBookID, group domain.VariantGroupID) error
}

// RecipeBooks holds the use cases for recipe books.
type RecipeBooks struct {
	store   RecipeBookStore
	compare domain.CompareNames
}

// NewRecipeBooks returns the recipe book use cases over store. Names sort by
// compare.
func NewRecipeBooks(store RecipeBookStore, compare domain.CompareNames) *RecipeBooks {
	return &RecipeBooks{store: store, compare: compare}
}

// List returns every recipe book, empty ones included, sorted by name.
func (b *RecipeBooks) List(ctx context.Context) ([]RecipeBookSummary, error) {
	books, err := b.store.ListRecipeBooks(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(books, func(x, y RecipeBookSummary) int {
		return cmp.Or(b.compare(x.Name, y.Name), cmp.Compare(x.ID, y.ID))
	})
	return books, nil
}

// Create makes an empty recipe book named name, trimmed.
func (b *RecipeBooks) Create(ctx context.Context, name string) (domain.RecipeBook, error) {
	name, err := b.checkName(ctx, 0, name)
	if err != nil {
		return domain.RecipeBook{}, err
	}
	return b.store.CreateRecipeBook(ctx, name)
}

// Rename changes a recipe book's name.
func (b *RecipeBooks) Rename(ctx context.Context, id domain.RecipeBookID, name string) (domain.RecipeBook, error) {
	name, err := b.checkName(ctx, id, name)
	if err != nil {
		return domain.RecipeBook{}, err
	}
	if err := b.store.RenameRecipeBook(ctx, id, name); err != nil {
		return domain.RecipeBook{}, err
	}
	return domain.RecipeBook{ID: id, Name: name}, nil
}

// Delete deletes a recipe book. Its recipes and variant groups
// stay in the library.
func (b *RecipeBooks) Delete(ctx context.Context, id domain.RecipeBookID) error {
	return b.store.DeleteRecipeBook(ctx, id)
}

// Get returns a recipe book with its contents.
func (b *RecipeBooks) Get(ctx context.Context, id domain.RecipeBookID) (RecipeBookDocument, error) {
	return b.store.RecipeBook(ctx, id)
}

// AddRecipe files a recipe in a book, on its own even when it is a variant.
// Filing it twice has the same effect as once. Its other books don't change.
func (b *RecipeBooks) AddRecipe(ctx context.Context, id domain.RecipeBookID, recipe domain.RecipeID) error {
	return b.store.AddRecipeToBook(ctx, id, recipe)
}

// RemoveRecipe takes a recipe out of a book, and succeeds if it isn't there.
// It stays in the library and in its other books, and in this one while a filed
// variant group includes it.
func (b *RecipeBooks) RemoveRecipe(ctx context.Context, id domain.RecipeBookID, recipe domain.RecipeID) error {
	return b.store.RemoveRecipeFromBook(ctx, id, recipe)
}

// AddVariantGroup files a whole variant group in a book, which then contains
// whichever recipes the group has at the time. Filing it twice has the same
// effect as once.
func (b *RecipeBooks) AddVariantGroup(ctx context.Context, id domain.RecipeBookID, group domain.VariantGroupID) error {
	return b.store.AddVariantGroupToBook(ctx, id, group)
}

// RemoveVariantGroup takes a variant group out of a book, and succeeds if it
// isn't there. The group keeps its recipes, and those filed in the book on
// their own stay in it.
func (b *RecipeBooks) RemoveVariantGroup(ctx context.Context, id domain.RecipeBookID, group domain.VariantGroupID) error {
	return b.store.RemoveVariantGroupFromBook(ctx, id, group)
}

// checkName returns name trimmed if book id may take it, by uniqueName's rule.
// An id of 0 is a book not yet made.
func (b *RecipeBooks) checkName(ctx context.Context, id domain.RecipeBookID, name string) (string, error) {
	books, err := b.store.ListRecipeBooks(ctx)
	if err != nil {
		return "", err
	}
	names := make(map[domain.RecipeBookID]string, len(books))
	for _, book := range books {
		names[book.ID] = book.Name
	}
	return uniqueName(names, id, name, nameRefusals{empty: ErrRecipeBookNameEmpty, taken: ErrRecipeBookNameTaken, notFound: ErrRecipeBookNotFound})
}
