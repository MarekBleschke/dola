package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

// MealTypes reads ziva's shared meal types straight from meal prep's table.
type MealTypes struct {
	db *sql.DB
}

// NewMealTypes returns the meal-type read port over db.
func NewMealTypes(db *sql.DB) *MealTypes {
	return &MealTypes{db: db}
}

// ListMealTypes returns every meal type in list order.
func (s *MealTypes) ListMealTypes(ctx context.Context) ([]domain.MealType, error) {
	rows, err := connection(ctx, s.db).QueryContext(ctx, `SELECT id, name FROM mealprep_meal_types ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("listing meal types: %w", err)
	}
	defer func() { _ = rows.Close() }()
	mealTypes := []domain.MealType{}
	for rows.Next() {
		var mealType domain.MealType
		if err := rows.Scan(&mealType.ID, &mealType.Name); err != nil {
			return nil, fmt.Errorf("reading a meal type: %w", err)
		}
		mealTypes = append(mealTypes, mealType)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing meal types: %w", err)
	}
	return mealTypes, nil
}
