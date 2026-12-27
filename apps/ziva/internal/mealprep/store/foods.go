package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// Foods keeps the user's foods and their portions in SQLite.
type Foods struct {
	db *sql.DB
}

// NewFoods returns the food store over db.
func NewFoods(db *sql.DB) *Foods {
	return &Foods{db: db}
}

// conn is what the store queries through: the transaction ctx carries, or
// else its own database.
func (s *Foods) conn(ctx context.Context) conn {
	return connection(ctx, s.db)
}

const selectFoods = `SELECT id, name, basis, calories, protein, carbs, fat, barcode, catalog_key, revision FROM mealprep_foods`

// ListFoods returns every food with its portions. Names sort in the use case.
func (s *Foods) ListFoods(ctx context.Context) ([]domain.Food, error) {
	foods, err := queryFoods(ctx, s.conn(ctx), selectFoods+` ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("listing foods: %w", err)
	}
	portions, err := queryPortions(ctx, s.conn(ctx), `SELECT food_id, name, amount FROM mealprep_food_portions ORDER BY food_id, position`)
	if err != nil {
		return nil, fmt.Errorf("listing food portions: %w", err)
	}
	for i := range foods {
		if found, ok := portions[foods[i].ID]; ok {
			foods[i].Portions = found
		}
	}
	return foods, nil
}

// Food returns one food, or ErrFoodNotFound.
func (s *Foods) Food(ctx context.Context, id domain.FoodID) (domain.Food, error) {
	foods, err := queryFoods(ctx, s.conn(ctx), selectFoods+` WHERE id = ?`, id)
	if err != nil {
		return domain.Food{}, fmt.Errorf("reading food %d: %w", id, err)
	}
	if len(foods) == 0 {
		return domain.Food{}, fmt.Errorf("reading food %d: %w", id, app.ErrFoodNotFound)
	}
	return s.withPortions(ctx, foods[0])
}

// FoodByBarcode returns the food with that GTIN-14, if there is one.
func (s *Foods) FoodByBarcode(ctx context.Context, gtin14 string) (domain.Food, bool, error) {
	foods, err := queryFoods(ctx, s.conn(ctx), selectFoods+` WHERE barcode = ?`, gtin14)
	if err != nil {
		return domain.Food{}, false, fmt.Errorf("finding a food by barcode: %w", err)
	}
	if len(foods) == 0 {
		return domain.Food{}, false, nil
	}
	food, err := s.withPortions(ctx, foods[0])
	return food, err == nil, err
}

// FoodByCatalogKey returns the food copied from the Catalog product with that
// key, if there is one.
func (s *Foods) FoodByCatalogKey(ctx context.Context, key string) (domain.Food, bool, error) {
	foods, err := queryFoods(ctx, s.conn(ctx), selectFoods+` WHERE catalog_key = ?`, key)
	if err != nil {
		return domain.Food{}, false, fmt.Errorf("finding a food by Catalog key: %w", err)
	}
	if len(foods) == 0 {
		return domain.Food{}, false, nil
	}
	food, err := s.withPortions(ctx, foods[0])
	return food, err == nil, err
}

// CreateFood stores a new food under a new id, at revision 1.
func (s *Foods) CreateFood(ctx context.Context, food domain.Food) (domain.Food, error) {
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO mealprep_foods (name, basis, calories, protein, carbs, fat, barcode, catalog_key)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			food.Name, string(food.Basis), food.Macros.Calories, food.Macros.Protein, food.Macros.Carbs, food.Macros.Fat,
			nullText(food.Barcode), nullText(food.CatalogKey))
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		food.ID = domain.FoodID(id)
		return insertPortions(ctx, tx, food)
	})
	if err != nil {
		return domain.Food{}, fmt.Errorf("creating a food: %w", barcodeTaken(err))
	}
	return s.Food(ctx, food.ID)
}

// UpdateFood replaces the food with food's id, its portions included, and moves
// its revision on, as long as it's still at revision. The UPDATE itself compares
// the revision, so of two saves from the same revision only the first can land.
func (s *Foods) UpdateFood(ctx context.Context, food domain.Food, revision int64) (domain.Food, error) {
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `
			UPDATE mealprep_foods
			SET revision = revision + 1, name = ?, basis = ?, calories = ?, protein = ?, carbs = ?, fat = ?, barcode = ?
			WHERE id = ? AND revision = ?`,
			food.Name, string(food.Basis), food.Macros.Calories, food.Macros.Protein, food.Macros.Carbs, food.Macros.Fat,
			nullText(food.Barcode), food.ID, revision)
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if updated == 0 {
			// recipesUsing says when the food is gone.
			_, err := recipesUsing(ctx, tx, food.ID)
			return orElse(err, app.ErrStaleFood)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM mealprep_food_portions WHERE food_id = ?`, food.ID); err != nil {
			return err
		}
		return insertPortions(ctx, tx, food)
	})
	if err != nil {
		return domain.Food{}, fmt.Errorf("updating food %d: %w", food.ID, barcodeTaken(err))
	}
	return s.Food(ctx, food.ID)
}

// RecipesUsingFood counts the recipes with an ingredient linked to the food.
func (s *Foods) RecipesUsingFood(ctx context.Context, id domain.FoodID) (int, error) {
	count, err := recipesUsing(ctx, s.conn(ctx), id)
	if err != nil {
		return 0, fmt.Errorf("counting the recipes using food %d: %w", id, err)
	}
	return count, nil
}

// DeleteFood removes a food; its portions and remembered links go with it, and
// the schema unlinks the ingredients linked to it. It returns how many recipes
// those ingredients are in.
func (s *Foods) DeleteFood(ctx context.Context, id domain.FoodID) (int, error) {
	var unlinked int
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		count, err := recipesUsing(ctx, tx, id)
		if err != nil {
			return err
		}
		unlinked = count
		result, err := tx.ExecContext(ctx, `DELETE FROM mealprep_foods WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if deleted, err := result.RowsAffected(); err != nil || deleted == 0 {
			return orElse(err, app.ErrFoodNotFound)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("deleting food %d: %w", id, err)
	}
	return unlinked, nil
}

// recipesUsing counts the recipes linked to a food, or returns
// app.ErrFoodNotFound.
func recipesUsing(ctx context.Context, q queryer, id domain.FoodID) (int, error) {
	var exists bool
	var count int
	err := q.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM mealprep_foods WHERE id = ?1),
			(SELECT count(DISTINCT recipe_id) FROM mealprep_ingredients WHERE food_id = ?1)`, id).Scan(&exists, &count)
	if err != nil {
		return 0, err
	}
	if !exists {
		return 0, app.ErrFoodNotFound
	}
	return count, nil
}

// orElse returns err, or otherwise when err is nil.
func orElse(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

func barcodeTaken(err error) error {
	if isUniqueViolation(err) {
		return app.ErrFoodBarcodeTaken
	}
	return err
}

func nullText(text string) sql.NullString {
	return sql.NullString{String: text, Valid: text != ""}
}

func insertPortions(ctx context.Context, tx *sql.Tx, food domain.Food) error {
	for position, portion := range food.Portions {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO mealprep_food_portions (food_id, position, name, amount) VALUES (?, ?, ?, ?)`,
			food.ID, position, portion.Name, portion.Amount); err != nil {
			return err
		}
	}
	return nil
}

func queryFoods(ctx context.Context, q queryer, query string, args ...any) ([]domain.Food, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	foods := []domain.Food{}
	for rows.Next() {
		food := domain.Food{Portions: []domain.Portion{}}
		var basis string
		var barcode, catalogKey sql.NullString
		if err := rows.Scan(&food.ID, &food.Name, &basis,
			&food.Macros.Calories, &food.Macros.Protein, &food.Macros.Carbs, &food.Macros.Fat, &barcode, &catalogKey, &food.Revision); err != nil {
			return nil, err
		}
		food.Basis = domain.Basis(basis)
		food.Barcode = barcode.String
		food.CatalogKey = catalogKey.String
		foods = append(foods, food)
	}
	return foods, rows.Err()
}

func (s *Foods) withPortions(ctx context.Context, food domain.Food) (domain.Food, error) {
	portions, err := queryPortions(ctx, s.conn(ctx),
		`SELECT food_id, name, amount FROM mealprep_food_portions WHERE food_id = ? ORDER BY position`, food.ID)
	if err != nil {
		return domain.Food{}, fmt.Errorf("reading the portions of food %d: %w", food.ID, err)
	}
	if found, ok := portions[food.ID]; ok {
		food.Portions = found
	}
	return food, nil
}

func queryPortions(ctx context.Context, q queryer, query string, args ...any) (map[domain.FoodID][]domain.Portion, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	portions := map[domain.FoodID][]domain.Portion{}
	for rows.Next() {
		var id domain.FoodID
		var portion domain.Portion
		if err := rows.Scan(&id, &portion.Name, &portion.Amount); err != nil {
			return nil, err
		}
		portions[id] = append(portions[id], portion)
	}
	return portions, rows.Err()
}
