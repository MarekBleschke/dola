package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// IngredientLinks keeps the remembered ingredient-name links in SQLite.
type IngredientLinks struct {
	db *sql.DB
}

// NewIngredientLinks returns the link memory over db.
func NewIngredientLinks(db *sql.DB) *IngredientLinks {
	return &IngredientLinks{db: db}
}

// conn is what the store queries through: the transaction ctx carries, or
// else its own database.
func (s *IngredientLinks) conn(ctx context.Context) conn {
	return connection(ctx, s.db)
}

// RememberedLinks returns, for each remembered name, the food it was linked to
// most recently. Deleted foods' links are gone with them.
func (s *IngredientLinks) RememberedLinks(ctx context.Context) (domain.RememberedLinks, error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT name, food_id FROM mealprep_ingredient_links AS link
		WHERE sequence = (SELECT max(sequence) FROM mealprep_ingredient_links WHERE name = link.name)`)
	if err != nil {
		return nil, fmt.Errorf("reading remembered links: %w", err)
	}
	defer func() { _ = rows.Close() }()
	links := domain.RememberedLinks{}
	for rows.Next() {
		var name string
		var food domain.FoodID
		if err := rows.Scan(&name, &food); err != nil {
			return nil, fmt.Errorf("reading remembered links: %w", err)
		}
		links[name] = food
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading remembered links: %w", err)
	}
	return links, nil
}

// RememberLinks records links as made now, later ones more recent than earlier
// ones. A link to a food that is gone is skipped.
func (s *IngredientLinks) RememberLinks(ctx context.Context, links []domain.IngredientLink) error {
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		for _, link := range links {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO mealprep_ingredient_links (name, food_id, sequence)
				SELECT ?1, id, (SELECT coalesce(max(sequence), 0) + 1 FROM mealprep_ingredient_links)
				FROM mealprep_foods WHERE id = ?2
				ON CONFLICT (name, food_id) DO UPDATE SET sequence = excluded.sequence`,
				link.Name, link.Food); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("remembering links: %w", err)
	}
	return nil
}
