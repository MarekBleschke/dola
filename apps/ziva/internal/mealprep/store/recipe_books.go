package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// RecipeBooks keeps the recipe books in SQLite.
type RecipeBooks struct {
	db *sql.DB
}

// NewRecipeBooks returns the recipe book store over db.
func NewRecipeBooks(db *sql.DB) *RecipeBooks {
	return &RecipeBooks{db: db}
}

// ListRecipeBooks returns every book, counting a variant that is filed both on
// its own and through its group once. Names sort in the use case, because
// SQLite only knows byte order.
func (s *RecipeBooks) ListRecipeBooks(ctx context.Context) ([]app.RecipeBookSummary, error) {
	rows, err := connection(ctx, s.db).QueryContext(ctx, `
		SELECT b.id, b.name, (
			SELECT count(*) FROM mealprep_recipes r
			WHERE r.id IN (SELECT recipe_id FROM mealprep_recipe_book_recipes WHERE book_id = b.id)
			   OR r.variant_group_id IN (SELECT variant_group_id FROM mealprep_recipe_book_variant_groups WHERE book_id = b.id)),
			(SELECT json_group_array(recipe_id ORDER BY recipe_id) FROM mealprep_recipe_book_recipes WHERE book_id = b.id),
			(SELECT json_group_array(variant_group_id ORDER BY variant_group_id) FROM mealprep_recipe_book_variant_groups WHERE book_id = b.id)
		FROM mealprep_recipe_books b`)
	if err != nil {
		return nil, fmt.Errorf("listing recipe books: %w", err)
	}
	defer func() { _ = rows.Close() }()

	books := []app.RecipeBookSummary{}
	for rows.Next() {
		var book app.RecipeBookSummary
		var recipes, groups []byte
		if err := rows.Scan(&book.ID, &book.Name, &book.RecipeCount, &recipes, &groups); err != nil {
			return nil, fmt.Errorf("reading a recipe book: %w", err)
		}
		if err := errors.Join(json.Unmarshal(recipes, &book.Recipes), json.Unmarshal(groups, &book.Groups)); err != nil {
			return nil, fmt.Errorf("reading what is in recipe book %d: %w", book.ID, err)
		}
		books = append(books, book)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing recipe books: %w", err)
	}
	return books, nil
}

// CreateRecipeBook stores a new, empty book.
func (s *RecipeBooks) CreateRecipeBook(ctx context.Context, name string) (domain.RecipeBook, error) {
	var id domain.RecipeBookID
	err := connection(ctx, s.db).QueryRowContext(ctx,
		`INSERT INTO mealprep_recipe_books (name) VALUES (?) RETURNING id`, name).Scan(&id)
	if isUniqueViolation(err) {
		return domain.RecipeBook{}, app.ErrRecipeBookNameTaken
	}
	if err != nil {
		return domain.RecipeBook{}, fmt.Errorf("creating a recipe book: %w", err)
	}
	return domain.RecipeBook{ID: id, Name: name}, nil
}

// RenameRecipeBook changes a book's name.
func (s *RecipeBooks) RenameRecipeBook(ctx context.Context, id domain.RecipeBookID, name string) error {
	result, err := connection(ctx, s.db).ExecContext(ctx, `UPDATE mealprep_recipe_books SET name = ? WHERE id = ?`, name, id)
	if isUniqueViolation(err) {
		return app.ErrRecipeBookNameTaken
	}
	if err != nil {
		return fmt.Errorf("renaming recipe book %d: %w", id, err)
	}
	return recipeBookFound(result, "renaming", id)
}

// DeleteRecipeBook deletes the book. What was filed in it goes with it by
// cascade, and the recipes and variant groups stay.
func (s *RecipeBooks) DeleteRecipeBook(ctx context.Context, id domain.RecipeBookID) error {
	result, err := connection(ctx, s.db).ExecContext(ctx, `DELETE FROM mealprep_recipe_books WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting recipe book %d: %w", id, err)
	}
	return recipeBookFound(result, "deleting", id)
}

// RecipeBook returns the book with its contents.
func (s *RecipeBooks) RecipeBook(ctx context.Context, id domain.RecipeBookID) (app.RecipeBookDocument, error) {
	// An empty book is one row naming nothing.
	rows, err := connection(ctx, s.db).QueryContext(ctx, `
		SELECT b.name, f.recipe_id, f.variant_group_id
		FROM mealprep_recipe_books b
		LEFT JOIN (
			SELECT book_id, recipe_id, NULL AS variant_group_id FROM mealprep_recipe_book_recipes
			UNION ALL
			SELECT book_id, NULL, variant_group_id FROM mealprep_recipe_book_variant_groups
		) f ON f.book_id = b.id
		WHERE b.id = ?
		ORDER BY f.recipe_id, f.variant_group_id`, id)
	if err != nil {
		return app.RecipeBookDocument{}, fmt.Errorf("reading recipe book %d: %w", id, err)
	}
	defer func() { _ = rows.Close() }()

	book := app.RecipeBookDocument{RecipeBook: domain.RecipeBook{ID: id}, Recipes: []domain.RecipeID{}, Groups: []domain.VariantGroupID{}}
	found := false
	for rows.Next() {
		var recipe, group sql.NullInt64
		if err := rows.Scan(&book.Name, &recipe, &group); err != nil {
			return app.RecipeBookDocument{}, fmt.Errorf("reading recipe book %d: %w", id, err)
		}
		found = true
		if recipe.Valid {
			book.Recipes = append(book.Recipes, domain.RecipeID(recipe.Int64))
		}
		if group.Valid {
			book.Groups = append(book.Groups, domain.VariantGroupID(group.Int64))
		}
	}
	if err := rows.Err(); err != nil {
		return app.RecipeBookDocument{}, fmt.Errorf("reading recipe book %d: %w", id, err)
	}
	if !found {
		return app.RecipeBookDocument{}, app.ErrRecipeBookNotFound
	}
	return book, nil
}

// AddRecipeToBook files the recipe in the book.
func (s *RecipeBooks) AddRecipeToBook(ctx context.Context, id domain.RecipeBookID, recipe domain.RecipeID) error {
	return s.changeFiling(ctx, id, int64(recipe), filedRecipes,
		`INSERT INTO mealprep_recipe_book_recipes (book_id, recipe_id) VALUES (?, ?) ON CONFLICT DO NOTHING`)
}

// RemoveRecipeFromBook takes the recipe out of the book.
func (s *RecipeBooks) RemoveRecipeFromBook(ctx context.Context, id domain.RecipeBookID, recipe domain.RecipeID) error {
	return s.changeFiling(ctx, id, int64(recipe), filedRecipes,
		`DELETE FROM mealprep_recipe_book_recipes WHERE book_id = ? AND recipe_id = ?`)
}

// AddVariantGroupToBook files the whole group in the book.
func (s *RecipeBooks) AddVariantGroupToBook(ctx context.Context, id domain.RecipeBookID, group domain.VariantGroupID) error {
	return s.changeFiling(ctx, id, int64(group), filedVariantGroups,
		`INSERT INTO mealprep_recipe_book_variant_groups (book_id, variant_group_id) VALUES (?, ?) ON CONFLICT DO NOTHING`)
}

// RemoveVariantGroupFromBook takes the group out of the book.
func (s *RecipeBooks) RemoveVariantGroupFromBook(ctx context.Context, id domain.RecipeBookID, group domain.VariantGroupID) error {
	return s.changeFiling(ctx, id, int64(group), filedVariantGroups,
		`DELETE FROM mealprep_recipe_book_variant_groups WHERE book_id = ? AND variant_group_id = ?`)
}

// filable is a kind of thing a book can hold: what to call it, the query for
// whether one exists, and the error when it doesn't.
type filable struct {
	name    string
	exists  string
	unknown error
}

var (
	filedRecipes       = filable{"recipe", `SELECT EXISTS (SELECT 1 FROM mealprep_recipes WHERE id = ?)`, app.ErrRecipeNotFound}
	filedVariantGroups = filable{"variant group", `SELECT EXISTS (SELECT 1 FROM mealprep_variant_groups WHERE id = ?)`, app.ErrVariantGroupNotFound}
)

// changeFiling runs change with the ids of a book and an item of kind, once
// both are known to exist.
func (s *RecipeBooks) changeFiling(ctx context.Context, id domain.RecipeBookID, item int64, kind filable, change string) error {
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		var bookExists, itemExists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mealprep_recipe_books WHERE id = ?)`, id).Scan(&bookExists); err != nil {
			return err
		}
		if !bookExists {
			return app.ErrRecipeBookNotFound
		}
		if err := tx.QueryRowContext(ctx, kind.exists, item).Scan(&itemExists); err != nil {
			return err
		}
		if !itemExists {
			return kind.unknown
		}
		_, err := tx.ExecContext(ctx, change, id, item)
		return err
	})
	if err != nil && !errors.Is(err, app.ErrRecipeBookNotFound) && !errors.Is(err, kind.unknown) {
		return fmt.Errorf("changing whether %s %d is in recipe book %d: %w", kind.name, item, id, err)
	}
	return err
}

// recipeBookFound returns ErrRecipeBookNotFound when a change to book id
// touched no row.
func recipeBookFound(result sql.Result, doing string, id domain.RecipeBookID) error {
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s recipe book %d: %w", doing, id, err)
	}
	if changed == 0 {
		return app.ErrRecipeBookNotFound
	}
	return nil
}
