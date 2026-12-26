package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// queryer is what reads need of a database or a transaction.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// foodLink is an ingredient's food_id as read: the food's id, or none.
func foodLink(id sql.NullInt64) *domain.Food {
	if !id.Valid {
		return nil
	}
	return &domain.Food{ID: domain.FoodID(id.Int64)}
}

// foodID is what an ingredient's food_id column holds.
func foodID(ingredient domain.Ingredient) sql.NullInt64 {
	if ingredient.Food == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(ingredient.Food.ID), Valid: true}
}

// attachFoods replaces the bare food links that reading left in each list of
// ingredients with the whole foods, portions included, so their macros can be
// computed.
func attachFoods(ctx context.Context, q queryer, lists ...[]domain.Ingredient) error {
	ids := []domain.FoodID{}
	for _, ingredients := range lists {
		for _, ingredient := range ingredients {
			if ingredient.Food != nil {
				ids = append(ids, ingredient.Food.ID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	foods, err := queryFoods(ctx, q, selectFoods+` WHERE id IN (SELECT value FROM json_each(?))`, string(encoded))
	if err != nil {
		return err
	}
	portions, err := queryPortions(ctx, q, `
		SELECT food_id, name, amount FROM mealprep_food_portions
		WHERE food_id IN (SELECT value FROM json_each(?)) ORDER BY food_id, position`, string(encoded))
	if err != nil {
		return err
	}
	byID := make(map[domain.FoodID]*domain.Food, len(foods))
	for i := range foods {
		if found, ok := portions[foods[i].ID]; ok {
			foods[i].Portions = found
		}
		byID[foods[i].ID] = &foods[i]
	}
	for _, ingredients := range lists {
		for i := range ingredients {
			if ingredients[i].Food != nil {
				ingredients[i].Food = byID[ingredients[i].Food.ID]
			}
		}
	}
	return nil
}
