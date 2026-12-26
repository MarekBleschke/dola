package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// VariantGroups keeps the variant groups in SQLite. Which group a recipe
// belongs to is kept with the recipe, by Recipes.
type VariantGroups struct {
	db *sql.DB
}

// NewVariantGroups returns the variant group store over db.
func NewVariantGroups(db *sql.DB) *VariantGroups {
	return &VariantGroups{db: db}
}

// ListVariantGroups returns every group. Names sort in the use case, because
// SQLite only knows byte order.
func (s *VariantGroups) ListVariantGroups(ctx context.Context) ([]domain.VariantGroup, error) {
	rows, err := connection(ctx, s.db).QueryContext(ctx, `SELECT id, name FROM mealprep_variant_groups`)
	if err != nil {
		return nil, fmt.Errorf("listing variant groups: %w", err)
	}
	defer func() { _ = rows.Close() }()

	groups := []domain.VariantGroup{}
	for rows.Next() {
		var group domain.VariantGroup
		if err := rows.Scan(&group.ID, &group.Name); err != nil {
			return nil, fmt.Errorf("reading a variant group: %w", err)
		}
		groups = append(groups, group)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing variant groups: %w", err)
	}
	return groups, nil
}

// CreateVariantGroup stores a new, empty group.
func (s *VariantGroups) CreateVariantGroup(ctx context.Context, name string) (domain.VariantGroup, error) {
	var id domain.VariantGroupID
	err := connection(ctx, s.db).QueryRowContext(ctx,
		`INSERT INTO mealprep_variant_groups (name) VALUES (?) RETURNING id`, name).Scan(&id)
	if isUniqueViolation(err) {
		return domain.VariantGroup{}, app.ErrVariantGroupNameTaken
	}
	if err != nil {
		return domain.VariantGroup{}, fmt.Errorf("creating a variant group: %w", err)
	}
	return domain.VariantGroup{ID: id, Name: name}, nil
}

// RenameVariantGroup changes a group's name. Recipes hold its id, so they
// follow, and keep their own names.
func (s *VariantGroups) RenameVariantGroup(ctx context.Context, id domain.VariantGroupID, name string) error {
	result, err := connection(ctx, s.db).ExecContext(ctx, `UPDATE mealprep_variant_groups SET name = ? WHERE id = ?`, name, id)
	if isUniqueViolation(err) {
		return app.ErrVariantGroupNameTaken
	}
	if err != nil {
		return fmt.Errorf("renaming variant group %d: %w", id, err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("renaming variant group %d: %w", id, err)
	}
	if changed == 0 {
		return app.ErrVariantGroupNotFound
	}
	return nil
}

// VariantGroupDeletion counts the group's recipes and the plan meals that use
// them.
func (s *VariantGroups) VariantGroupDeletion(ctx context.Context, id domain.VariantGroupID) (app.VariantGroupDeletion, error) {
	var deletion app.VariantGroupDeletion
	var exists bool
	err := connection(ctx, s.db).QueryRowContext(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM mealprep_variant_groups WHERE id = ?1),
			(SELECT count(*) FROM mealprep_recipes WHERE variant_group_id = ?1),
			(SELECT count(*) FROM mealprep_plan_meals m
				JOIN mealprep_recipes r ON r.id = m.recipe_id WHERE r.variant_group_id = ?1)`,
		id).Scan(&exists, &deletion.RecipeCount, &deletion.PlaceholderMealCount)
	if err != nil {
		return app.VariantGroupDeletion{}, fmt.Errorf("previewing the deletion of variant group %d: %w", id, err)
	}
	if !exists {
		return app.VariantGroupDeletion{}, app.ErrVariantGroupNotFound
	}
	return deletion, nil
}

// DeleteVariantGroup deletes the group, deleting its recipes as DeleteRecipe
// does with app.DeleteRecipes or else ungrouping them at their next revision,
// all in one transaction.
func (s *VariantGroups) DeleteVariantGroup(ctx context.Context, id domain.VariantGroupID, mode app.GroupDeletionMode) error {
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		if mode == app.DeleteRecipes {
			if err := deleteMembers(ctx, tx, id); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `
			UPDATE mealprep_recipes SET variant_group_id = NULL, revision = revision + 1
			WHERE variant_group_id = ?`, id); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM mealprep_variant_groups WHERE id = ?`, id)
		if err != nil {
			return err
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if deleted == 0 {
			return app.ErrVariantGroupNotFound
		}
		return nil
	})
	if err != nil && !errors.Is(err, app.ErrVariantGroupNotFound) {
		return fmt.Errorf("deleting variant group %d: %w", id, err)
	}
	return err
}

// deleteMembers deletes each of the group's recipes in tx, as by hand.
func deleteMembers(ctx context.Context, tx *sql.Tx, id domain.VariantGroupID) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM mealprep_recipes WHERE variant_group_id = ?`, id)
	if err != nil {
		return err
	}
	members := []domain.RecipeID{}
	for rows.Next() {
		var member domain.RecipeID
		if err := rows.Scan(&member); err != nil {
			_ = rows.Close()
			return err
		}
		members = append(members, member)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, member := range members {
		if err := deleteRecipe(ctx, tx, member); err != nil {
			return err
		}
	}
	return nil
}

// variantGroupID is the column value naming the recipe's group, NULL for none.
// It checks, in tx, that the group exists, so that a group gone is told apart
// from any other broken reference.
func variantGroupID(ctx context.Context, tx *sql.Tx, recipe domain.Recipe) (sql.NullInt64, error) {
	if recipe.VariantGroup == nil {
		return sql.NullInt64{}, nil
	}
	id := int64(recipe.VariantGroup.ID)
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mealprep_variant_groups WHERE id = ?)`, id).Scan(&exists); err != nil {
		return sql.NullInt64{}, err
	}
	if !exists {
		return sql.NullInt64{}, app.ErrVariantGroupNotFound
	}
	return sql.NullInt64{Int64: id, Valid: true}, nil
}

// variantGroup is the group a recipe row names, from its id and name columns.
func variantGroup(id sql.NullInt64, name sql.NullString) *domain.VariantGroup {
	if !id.Valid {
		return nil
	}
	return &domain.VariantGroup{ID: domain.VariantGroupID(id.Int64), Name: name.String}
}
