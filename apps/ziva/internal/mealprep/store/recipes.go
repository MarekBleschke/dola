package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// Recipes keeps the recipe library in SQLite.
type Recipes struct {
	db *sql.DB
}

// NewRecipes returns the recipe store over db.
func NewRecipes(db *sql.DB) *Recipes {
	return &Recipes{db: db}
}

// conn is what the store queries through: the transaction ctx carries, or
// else its own database.
func (s *Recipes) conn(ctx context.Context) conn {
	return connection(ctx, s.db)
}

// ListRecipes returns every recipe's summary. Names sort in the use case, because
// SQLite only knows byte order.
func (s *Recipes) ListRecipes(ctx context.Context) ([]app.RecipeSummary, error) {
	tags, err := s.allTags(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing recipe tags: %w", err)
	}
	ingredients, err := s.allIngredients(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing recipe ingredients: %w", err)
	}

	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT r.id, r.name, r.servings,
			r.override_calories, r.override_protein, r.override_carbs, r.override_fat,
			(SELECT count(*) FROM mealprep_ingredients i WHERE i.recipe_id = r.id),
			(SELECT count(DISTINCT d.plan_id)
				FROM mealprep_plan_meals m
				JOIN mealprep_plan_days d ON d.id = m.day_id
				WHERE m.recipe_id = r.id),
			g.id, g.name
		FROM mealprep_recipes r
		LEFT JOIN mealprep_variant_groups g ON g.id = r.variant_group_id`)
	if err != nil {
		return nil, fmt.Errorf("listing recipes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	summaries := []app.RecipeSummary{}
	for rows.Next() {
		summary := app.RecipeSummary{Tags: []string{}}
		var override nullMacros
		var groupID sql.NullInt64
		var groupName sql.NullString
		if err := rows.Scan(&summary.ID, &summary.Name, &summary.Servings,
			&override.Calories, &override.Protein, &override.Carbs, &override.Fat,
			&summary.IngredientCount, &summary.UsedByPlanCount, &groupID, &groupName); err != nil {
			return nil, fmt.Errorf("reading a recipe: %w", err)
		}
		summary.MacroOverride = override.macros()
		summary.VariantGroup = variantGroup(groupID, groupName)
		summary.Ingredients = ingredients[summary.ID]
		if found, ok := tags[summary.ID]; ok {
			summary.Tags = found
		}
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing recipes: %w", err)
	}
	return summaries, nil
}

// allTags returns every recipe's tags, in the order Recipe reads them.
func (s *Recipes) allTags(ctx context.Context) (map[domain.RecipeID][]string, error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `SELECT recipe_id, tag FROM mealprep_recipe_tags ORDER BY recipe_id, tag`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	tags := map[domain.RecipeID][]string{}
	for rows.Next() {
		var id domain.RecipeID
		var tag string
		if err := rows.Scan(&id, &tag); err != nil {
			return nil, err
		}
		tags[id] = append(tags[id], tag)
	}
	return tags, rows.Err()
}

// CreateRecipe stores a new recipe under a new id.
func (s *Recipes) CreateRecipe(ctx context.Context, recipe domain.Recipe) (app.RecipeDocument, error) {
	override := toNullMacros(recipe.MacroOverride)
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		group, err := variantGroupID(ctx, tx, recipe)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO mealprep_recipes (name, servings,
				override_calories, override_protein, override_carbs, override_fat, description, variant_group_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			recipe.Name, recipe.Servings,
			override.Calories, override.Protein, override.Carbs, override.Fat,
			recipe.Description, group)
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		recipe.ID = domain.RecipeID(id)
		return insertParts(ctx, tx, recipe)
	})
	if err != nil {
		return app.RecipeDocument{}, fmt.Errorf("creating a recipe: %w", err)
	}
	return s.Recipe(ctx, recipe.ID)
}

// UpdateRecipe replaces the recipe with recipe's id and moves its revision on,
// as long as it's still at revision. The UPDATE itself compares the revision, so
// of two saves from the same revision only the first can land.
func (s *Recipes) UpdateRecipe(ctx context.Context, recipe domain.Recipe, revision int64) (app.RecipeDocument, error) {
	override := toNullMacros(recipe.MacroOverride)
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		group, err := variantGroupID(ctx, tx, recipe)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE mealprep_recipes
			SET revision = revision + 1, name = ?, servings = ?,
				override_calories = ?, override_protein = ?, override_carbs = ?, override_fat = ?,
				description = ?, variant_group_id = ?
			WHERE id = ? AND revision = ?`,
			recipe.Name, recipe.Servings,
			override.Calories, override.Protein, override.Carbs, override.Fat,
			recipe.Description, group, recipe.ID, revision)
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if updated == 0 {
			return whyNotUpdated(ctx, tx, recipe.ID)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM mealprep_recipe_tags WHERE recipe_id = ?`, recipe.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM mealprep_ingredients WHERE recipe_id = ?`, recipe.ID); err != nil {
			return err
		}
		return insertParts(ctx, tx, recipe)
	})
	if err != nil {
		return app.RecipeDocument{}, fmt.Errorf("updating recipe %d: %w", recipe.ID, err)
	}
	return s.Recipe(ctx, recipe.ID)
}

// whyNotUpdated tells a stale save from one for a recipe that doesn't exist.
func whyNotUpdated(ctx context.Context, tx *sql.Tx, id domain.RecipeID) error {
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mealprep_recipes WHERE id = ?)`, id).Scan(&exists)
	switch {
	case err != nil:
		return err
	case exists:
		return app.ErrStaleRecipe
	default:
		return app.ErrRecipeNotFound
	}
}

// insertParts stores the recipe's tags and ingredients, which have rows of their
// own.
func insertParts(ctx context.Context, tx *sql.Tx, recipe domain.Recipe) error {
	for _, tag := range recipe.Tags {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO mealprep_recipe_tags (recipe_id, tag) VALUES (?, ?)`, recipe.ID, tag); err != nil {
			return err
		}
	}
	for position, ingredient := range recipe.Ingredients {
		unit := sql.NullString{String: ingredient.Unit, Valid: ingredient.Unit != ""}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO mealprep_ingredients (recipe_id, position, amount, unit, name, food_id) VALUES (?, ?, ?, ?, ?, ?)`,
			recipe.ID, position, ingredient.Amount, unit, ingredient.Name, foodID(ingredient)); err != nil {
			return err
		}
	}
	return nil
}

// Recipe returns one whole recipe.
func (s *Recipes) Recipe(ctx context.Context, id domain.RecipeID) (app.RecipeDocument, error) {
	document := app.RecipeDocument{Recipe: domain.Recipe{ID: id}}
	var override nullMacros
	var groupID sql.NullInt64
	var groupName sql.NullString
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT r.revision, r.name, r.servings,
			r.override_calories, r.override_protein, r.override_carbs, r.override_fat, r.description,
			g.id, g.name
		FROM mealprep_recipes r
		LEFT JOIN mealprep_variant_groups g ON g.id = r.variant_group_id
		WHERE r.id = ?`, id).
		Scan(&document.Revision, &document.Name, &document.Servings,
			&override.Calories, &override.Protein, &override.Carbs, &override.Fat, &document.Description,
			&groupID, &groupName)
	document.MacroOverride = override.macros()
	document.VariantGroup = variantGroup(groupID, groupName)
	if errors.Is(err, sql.ErrNoRows) {
		return app.RecipeDocument{}, fmt.Errorf("reading recipe %d: %w", id, app.ErrRecipeNotFound)
	}
	if err != nil {
		return app.RecipeDocument{}, fmt.Errorf("reading recipe %d: %w", id, err)
	}

	if document.Tags, err = s.tags(ctx, id); err != nil {
		return app.RecipeDocument{}, fmt.Errorf("reading the tags of recipe %d: %w", id, err)
	}
	if document.Ingredients, err = s.ingredients(ctx, id); err != nil {
		return app.RecipeDocument{}, fmt.Errorf("reading the ingredients of recipe %d: %w", id, err)
	}
	if document.UsedBy, err = s.usedBy(ctx, id); err != nil {
		return app.RecipeDocument{}, fmt.Errorf("reading the plans using recipe %d: %w", id, err)
	}
	return document, nil
}

func (s *Recipes) tags(ctx context.Context, id domain.RecipeID) ([]string, error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `SELECT tag FROM mealprep_recipe_tags WHERE recipe_id = ? ORDER BY tag`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	tags := []string{}
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func (s *Recipes) ingredients(ctx context.Context, id domain.RecipeID) ([]domain.Ingredient, error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT amount, unit, name, food_id FROM mealprep_ingredients WHERE recipe_id = ? ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	ingredients := []domain.Ingredient{}
	for rows.Next() {
		var ingredient domain.Ingredient
		var unit sql.NullString
		var food sql.NullInt64
		if err := rows.Scan(&ingredient.Amount, &unit, &ingredient.Name, &food); err != nil {
			return nil, err
		}
		ingredient.Unit = unit.String
		ingredient.Food = foodLink(food)
		ingredients = append(ingredients, ingredient)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	return ingredients, attachFoods(ctx, s.conn(ctx), ingredients)
}

// allIngredients returns every recipe's ingredients with their foods.
func (s *Recipes) allIngredients(ctx context.Context) (map[domain.RecipeID][]domain.Ingredient, error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT recipe_id, amount, unit, name, food_id FROM mealprep_ingredients ORDER BY recipe_id, position`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	byRecipe := map[domain.RecipeID][]domain.Ingredient{}
	for rows.Next() {
		var id domain.RecipeID
		var ingredient domain.Ingredient
		var unit sql.NullString
		var food sql.NullInt64
		if err := rows.Scan(&id, &ingredient.Amount, &unit, &ingredient.Name, &food); err != nil {
			return nil, err
		}
		ingredient.Unit = unit.String
		ingredient.Food = foodLink(food)
		byRecipe[id] = append(byRecipe[id], ingredient)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	lists := make([][]domain.Ingredient, 0, len(byRecipe))
	for _, ingredients := range byRecipe {
		lists = append(lists, ingredients)
	}
	return byRecipe, attachFoods(ctx, s.conn(ctx), lists...)
}

func (s *Recipes) usedBy(ctx context.Context, id domain.RecipeID) ([]app.RecipeUse, error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT p.id, p.name, count(m.id)
		FROM mealprep_plan_meals m
		JOIN mealprep_plan_days d ON d.id = m.day_id
		JOIN mealprep_plans p ON p.id = d.plan_id
		WHERE m.recipe_id = ?
		GROUP BY p.id
		ORDER BY p.id`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	uses := []app.RecipeUse{}
	for rows.Next() {
		var use app.RecipeUse
		if err := rows.Scan(&use.PlanID, &use.PlanName, &use.MealCount); err != nil {
			return nil, err
		}
		uses = append(uses, use)
	}
	return uses, rows.Err()
}

// DeleteRecipe preserves meals as named placeholders before deleting the recipe.
// The name and affected plans are read inside the same transaction as the write.
func (s *Recipes) DeleteRecipe(ctx context.Context, id domain.RecipeID) error {
	return inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		return deleteRecipe(ctx, tx, id)
	})
}

// deleteRecipe deletes the recipe in tx, turning its meals into placeholders
// named after it and moving their plans' revisions on.
func deleteRecipe(ctx context.Context, tx *sql.Tx, id domain.RecipeID) error {
	var name string
	err := tx.QueryRowContext(ctx, `SELECT name FROM mealprep_recipes WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return app.ErrRecipeNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE mealprep_plans SET revision = revision + 1
		WHERE id IN (
			SELECT d.plan_id FROM mealprep_plan_days d
			JOIN mealprep_plan_meals m ON m.day_id = d.id WHERE m.recipe_id = ?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE mealprep_plan_meals SET recipe_id = NULL, placeholder_name = ? WHERE recipe_id = ?`, name, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM mealprep_recipes WHERE id = ?`, id)
	return err
}
