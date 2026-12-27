package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

// Foods reads the user's foods straight from meal prep's tables.
type Foods struct {
	db *sql.DB
}

// NewFoods returns the food read port over db.
func NewFoods(db *sql.DB) *Foods {
	return &Foods{db: db}
}

// Food returns one food with its portions in their order.
func (s *Foods) Food(ctx context.Context, id domain.FoodID) (domain.Food, error) {
	food := domain.Food{ID: id, Portions: []domain.Portion{}}
	err := connection(ctx, s.db).QueryRowContext(ctx, `
		SELECT name, basis, calories, protein, carbs, fat FROM mealprep_foods WHERE id = ?`, id,
	).Scan(&food.Name, &food.Basis, &food.Macros.Calories, &food.Macros.Protein, &food.Macros.Carbs, &food.Macros.Fat)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Food{}, app.ErrFoodNotFound
	}
	if err != nil {
		return domain.Food{}, fmt.Errorf("reading food %d: %w", id, err)
	}
	rows, err := connection(ctx, s.db).QueryContext(ctx, `
		SELECT name, amount FROM mealprep_food_portions WHERE food_id = ? ORDER BY position`, id)
	if err != nil {
		return domain.Food{}, fmt.Errorf("reading the portions of food %d: %w", id, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var portion domain.Portion
		if err := rows.Scan(&portion.Name, &portion.Amount); err != nil {
			return domain.Food{}, fmt.Errorf("reading a portion of food %d: %w", id, err)
		}
		food.Portions = append(food.Portions, portion)
	}
	if err := rows.Err(); err != nil {
		return domain.Food{}, fmt.Errorf("reading the portions of food %d: %w", id, err)
	}
	return food, nil
}
