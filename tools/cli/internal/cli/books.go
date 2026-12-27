package cli

import (
	"context"
	"encoding/json"
	"fmt"
)

var (
	listBooks  = Operation{"list-recipe-books", "GET", "/recipe-books"}
	getBook    = Operation{"get-recipe-book", "GET", "/recipe-books/{id}"}
	createBook = Operation{"create-recipe-book", "POST", "/recipe-books"}
	renameBook = Operation{"rename-recipe-book", "PATCH", "/recipe-books/{id}"}
	deleteBook = Operation{"delete-recipe-book", "DELETE", "/recipe-books/{id}"}

	addBookRecipe    = Operation{"add-recipe-to-recipe-book", "PUT", "/recipe-books/{id}/recipes/{recipeId}"}
	removeBookRecipe = Operation{"remove-recipe-from-recipe-book", "DELETE", "/recipe-books/{id}/recipes/{recipeId}"}
	addBookGroup     = Operation{"add-variant-group-to-recipe-book", "PUT", "/recipe-books/{id}/variant-groups/{groupId}"}
	removeBookGroup  = Operation{"remove-variant-group-from-recipe-book", "DELETE", "/recipe-books/{id}/variant-groups/{groupId}"}
)

var bookID = Param{Name: "id", Kind: Positive, Help: "The book's ID, from `ziva-cli books list`"}

// bookItem is a kind of thing that a book holds.
type bookItem struct {
	option    Param
	pathParam string // its ID in the API's path
	field     string // its ID in the result
}

var (
	bookRecipe = bookItem{Param{Name: "recipe", Kind: Positive, Required: true, Help: "The recipe's ID"}, "recipeId", "recipeId"}
	bookGroup  = bookItem{Param{Name: "variant-group", Kind: Positive, Required: true, Help: "The variant group's ID"}, "groupId", "variantGroupId"}
)

// bookFiling makes a command that files an item in a book, or takes it out.
func bookFiling(name, summary string, item bookItem, operation Operation, status string) Command {
	return Command{
		Name:     name,
		Summary:  summary,
		Args:     []Param{bookID},
		Options:  []Param{item.option},
		Examples: []string{fmt.Sprintf("ziva-cli %s 3 --%s 12", name, item.option.Name)},
		Uses:     []Use{{operation, []string{"id", item.pathParam}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			params := map[string]string{"id": call.Text("id"), item.pathParam: call.Text(item.option.Name)}
			if _, err := call.Send(ctx, operation, params, nil); err != nil {
				return nil, err
			}
			return map[string]any{"status": status, "bookId": call.Number("id"), item.field: call.Number(item.option.Name)}, nil
		},
	}
}

var bookCommands = []Command{
	{
		Name:     "books list",
		Summary:  "List the recipe books, sorted by name.",
		Examples: []string{"ziva-cli books list"},
		Uses:     []Use{{Operation: listBooks}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			data, err := call.Send(ctx, listBooks, nil, nil)
			if err != nil {
				return nil, err
			}
			// What a book holds is left to `books get`, to keep the rows short.
			var books []struct {
				ID          int64  `json:"id"`
				Name        string `json:"name"`
				RecipeCount int    `json:"recipeCount"`
			}
			if err := json.Unmarshal(data, &books); err != nil {
				return nil, fmt.Errorf("reading the recipe books: %w", err)
			}
			return books, nil
		},
	},
	{
		Name:     "books get",
		Summary:  "Read a recipe book with the IDs of the recipes and variant groups in it.",
		Args:     []Param{bookID},
		Examples: []string{"ziva-cli books get 3"},
		Uses:     []Use{{getBook, []string{"id"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, getBook, map[string]string{"id": call.Text("id")}, nil)
		},
	},
	{
		Name:     "books create",
		Summary:  "Create an empty recipe book and return it with its ID.",
		Options:  []Param{{Name: "name", Required: true, Help: "A name no other book has, ignoring case"}},
		Examples: []string{`ziva-cli books create --name "Weeknight dinners"`},
		Uses:     []Use{{createBook, []string{"name"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, createBook, nil, map[string]string{"name": call.Text("name")})
		},
	},
	{
		Name:     "books rename",
		Summary:  "Rename a recipe book.",
		Args:     []Param{bookID},
		Options:  []Param{{Name: "name", Required: true, Help: "A name no other book has, ignoring case"}},
		Examples: []string{`ziva-cli books rename 3 --name "Quick dinners"`},
		Uses:     []Use{{renameBook, []string{"id", "name"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, renameBook, map[string]string{"id": call.Text("id")}, map[string]string{"name": call.Text("name")})
		},
	},
	{
		Name:    "books delete",
		Summary: "Delete a recipe book, keeping its recipes and variant groups. Needs --yes.",
		Args:    []Param{bookID},
		Options: withDeleteOptions(),
		Examples: []string{
			"ziva-cli books delete 3 --dry-run",
			"ziva-cli books delete 3 --yes",
		},
		Uses: []Use{{getBook, []string{"id"}}, {deleteBook, []string{"id"}}},
		Run: runDelete(readBookDeletion, func(ctx context.Context, call *Call) error {
			_, err := call.Send(ctx, deleteBook, map[string]string{"id": call.Text("id")}, nil)
			return err
		}),
	},
	bookFiling("books add-recipe", "File a recipe in a book; its other books don't change.", bookRecipe, addBookRecipe, "added"),
	bookFiling("books remove-recipe", "Take a recipe out of a book, keeping it in the library.", bookRecipe, removeBookRecipe, "removed"),
	bookFiling("books add-variant-group", "File a whole variant group in a book, with whichever recipes it has at the time.", bookGroup, addBookGroup, "added"),
	bookFiling("books remove-variant-group", "Take a variant group out of a book, keeping the group.", bookGroup, removeBookGroup, "removed"),
}

// readBookDeletion reads what deleting the book undoes: what is filed in it.
func readBookDeletion(ctx context.Context, call *Call) (Deletion, error) {
	data, err := call.Send(ctx, getBook, map[string]string{"id": call.Text("id")}, nil)
	if err != nil {
		return Deletion{}, err
	}
	var book struct {
		Name            string
		RecipeIDs       []int64 `json:"recipeIds"`
		VariantGroupIDs []int64 `json:"variantGroupIds"`
	}
	if err := json.Unmarshal(data, &book); err != nil {
		return Deletion{}, fmt.Errorf("reading the recipe book to delete: %w", err)
	}
	effects := map[string]any{}
	if len(book.RecipeIDs) > 0 {
		effects["unfiledRecipeIds"] = book.RecipeIDs
	}
	if len(book.VariantGroupIDs) > 0 {
		effects["unfiledVariantGroupIds"] = book.VariantGroupIDs
	}
	return Deletion{
		Record:  map[string]any{"type": "recipe-book", "id": call.Number("id"), "name": book.Name},
		Effects: effects,
	}, nil
}
