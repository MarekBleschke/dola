package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// timeLayout matches the default of mealprep_plans.updated_at.
const timeLayout = "2006-01-02T15:04:05.000Z"

// Plans keeps plans in SQLite.
type Plans struct {
	db *sql.DB
}

// NewPlans returns the plan store over db.
func NewPlans(db *sql.DB) *Plans {
	return &Plans{db: db}
}

// ListPlans returns every plan document, never nil.
func (s *Plans) ListPlans(ctx context.Context) ([]app.Plan, error) {
	plans := []app.Plan{}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		ids, err := planIDs(ctx, tx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			plan, err := readPlan(ctx, tx, id)
			if err != nil {
				return err
			}
			plans = append(plans, plan)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("listing plans: %w", err)
	}
	return plans, nil
}

// GetPlan returns one plan document, or app.ErrPlanNotFound.
func (s *Plans) GetPlan(ctx context.Context, id int64) (app.Plan, error) {
	var plan app.Plan
	err := s.inTx(ctx, func(tx *sql.Tx) (err error) {
		plan, err = readPlan(ctx, tx, id)
		return err
	})
	if err != nil {
		return app.Plan{}, fmt.Errorf("reading plan %d: %w", id, err)
	}
	return plan, nil
}

// CreatePlan stores a plan with no days, at revision 1.
func (s *Plans) CreatePlan(ctx context.Context, name string, at time.Time) (app.Plan, error) {
	var plan app.Plan
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`INSERT INTO mealprep_plans (name, updated_at) VALUES (?, ?)`, name, formatTime(at))
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		plan, err = readPlan(ctx, tx, id)
		return err
	})
	if err != nil {
		return app.Plan{}, fmt.Errorf("creating a plan: %w", err)
	}
	return plan, nil
}

// AddPlan stores plan's document as a new plan at revision 1, not current. It all
// goes in one transaction, so a failure leaves no half-filled plan behind.
func (s *Plans) AddPlan(ctx context.Context, plan app.Plan) (app.Plan, error) {
	var added app.Plan
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`INSERT INTO mealprep_plans (name, updated_at) VALUES (?, ?)`, plan.Name, formatTime(plan.UpdatedAt))
		if err != nil {
			return err
		}
		if plan.ID, err = result.LastInsertId(); err != nil {
			return err
		}
		if err := replaceContents(ctx, tx, &plan); err != nil {
			return err
		}
		added, err = readPlan(ctx, tx, plan.ID)
		return err
	})
	if err != nil {
		return app.Plan{}, fmt.Errorf("adding a plan: %w", err)
	}
	return added, nil
}

// SavePlan replaces the document of plan.ID, if its stored revision is still
// plan.Revision. Checking that in the same write leaves no gap for another save.
func (s *Plans) SavePlan(ctx context.Context, plan app.Plan) (app.Plan, error) {
	var saved app.Plan
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := bumpRevision(ctx, tx, &plan); err != nil {
			return err
		}
		if err := replaceContents(ctx, tx, &plan); err != nil {
			return err
		}
		var err error
		saved, err = readPlan(ctx, tx, plan.ID)
		return err
	})
	if err != nil {
		return app.Plan{}, fmt.Errorf("saving plan %d: %w", plan.ID, err)
	}
	return saved, nil
}

// DeletePlan removes a plan and, by cascade, everything in it.
func (s *Plans) DeletePlan(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM mealprep_plans WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting plan %d: %w", id, err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("deleting plan %d: %w", id, err)
	}
	if deleted == 0 {
		return fmt.Errorf("deleting plan %d: %w", id, app.ErrPlanNotFound)
	}
	return nil
}

// CurrentPlan returns the id of the current plan, or nil when there is none.
func (s *Plans) CurrentPlan(ctx context.Context) (*int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM mealprep_plans WHERE is_current = 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the current plan: %w", err)
	}
	return &id, nil
}

// SetCurrentPlan makes id the only current plan, or leaves none current when id
// is nil. The old mark goes first, because the unique index allows only one, and
// comes back with the rollback when id is unknown.
func (s *Plans) SetCurrentPlan(ctx context.Context, id *int64) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE mealprep_plans SET is_current = 0 WHERE is_current = 1`); err != nil {
			return err
		}
		if id == nil {
			return nil
		}
		result, err := tx.ExecContext(ctx, `UPDATE mealprep_plans SET is_current = 1 WHERE id = ?`, *id)
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if updated == 0 {
			return app.ErrPlanNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("setting the current plan: %w", err)
	}
	return nil
}

// RecipesByID returns the recipes among ids that exist, leaving out their tags,
// which no plan needs. It is never nil.
func (s *Plans) RecipesByID(ctx context.Context, ids []domain.RecipeID) ([]domain.Recipe, error) {
	recipes := []domain.Recipe{}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		list, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		if recipes, err = readRecipes(ctx, tx, string(list)); err != nil {
			return err
		}
		return readIngredients(ctx, tx, string(list), recipes)
	})
	if err != nil {
		return nil, fmt.Errorf("reading recipes: %w", err)
	}
	return recipes, nil
}

// inTx runs work in one transaction, so that it sees a single version of a plan.
func (s *Plans) inTx(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func bumpRevision(ctx context.Context, tx *sql.Tx, plan *app.Plan) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE mealprep_plans SET name = ?, updated_at = ?, revision = revision + 1
		WHERE id = ? AND revision = ?`, plan.Name, formatTime(plan.UpdatedAt), plan.ID, plan.Revision)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated == 1 {
		return nil
	}

	var exists bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mealprep_plans WHERE id = ?)`, plan.ID).Scan(&exists)
	switch {
	case err != nil:
		return err
	case exists:
		return app.ErrStalePlan
	default:
		return app.ErrPlanNotFound
	}
}

func replaceContents(ctx context.Context, tx *sql.Tx, plan *app.Plan) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM mealprep_plan_days WHERE plan_id = ?`, plan.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mealprep_cook_order WHERE plan_id = ?`, plan.ID); err != nil {
		return err
	}
	for position, day := range plan.Days {
		if err := insertDay(ctx, tx, plan.ID, position, day); err != nil {
			return err
		}
	}
	for position, recipeID := range plan.CookOrder {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO mealprep_cook_order (plan_id, recipe_id, position) VALUES (?, ?, ?)`,
			plan.ID, recipeID, position)
		if err != nil {
			return err
		}
	}
	return nil
}

func insertDay(ctx context.Context, tx *sql.Tx, planID int64, position int, day app.PlanDay) error {
	result, err := tx.ExecContext(ctx,
		`INSERT INTO mealprep_plan_days (plan_id, position, label) VALUES (?, ?, ?)`, planID, position, day.Label)
	if err != nil {
		return err
	}
	dayID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	for mealPosition, meal := range day.Meals {
		placeholder := sql.NullString{String: meal.PlaceholderName, Valid: meal.RecipeID == nil}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO mealprep_plan_meals (day_id, position, meal_type_id, recipe_id, placeholder_name, servings)
			VALUES (?, ?, ?, ?, ?, ?)`,
			dayID, mealPosition, meal.MealTypeID, meal.RecipeID, placeholder, meal.Servings)
		if err != nil {
			return err
		}
	}
	return nil
}

func planIDs(ctx context.Context, tx *sql.Tx) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM mealprep_plans`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func readPlan(ctx context.Context, tx *sql.Tx, id int64) (app.Plan, error) {
	plan := app.Plan{ID: id}
	var updatedAt string
	err := tx.QueryRowContext(ctx,
		`SELECT revision, name, is_current, updated_at FROM mealprep_plans WHERE id = ?`, id).
		Scan(&plan.Revision, &plan.Name, &plan.Current, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return app.Plan{}, app.ErrPlanNotFound
	}
	if err != nil {
		return app.Plan{}, err
	}
	if plan.UpdatedAt, err = time.Parse(timeLayout, updatedAt); err != nil {
		return app.Plan{}, err
	}
	if plan.Days, err = readDays(ctx, tx, id); err != nil {
		return app.Plan{}, err
	}
	if plan.CookOrder, err = readCookOrder(ctx, tx, id); err != nil {
		return app.Plan{}, err
	}
	return plan, nil
}

// readDays returns a plan's days in order, each with its meals.
func readDays(ctx context.Context, tx *sql.Tx, planID int64) ([]app.PlanDay, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id, label FROM mealprep_plan_days WHERE plan_id = ? ORDER BY position`, planID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	days := []app.PlanDay{}
	dayIndex := map[int64]int{}
	for rows.Next() {
		var dayID int64
		day := app.PlanDay{Meals: []app.PlanMeal{}}
		if err := rows.Scan(&dayID, &day.Label); err != nil {
			return nil, err
		}
		dayIndex[dayID] = len(days)
		days = append(days, day)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return days, readMeals(ctx, tx, planID, days, dayIndex)
}

func readMeals(ctx context.Context, tx *sql.Tx, planID int64, days []app.PlanDay, dayIndex map[int64]int) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT m.day_id, m.meal_type_id, m.recipe_id, m.placeholder_name, m.servings
		FROM mealprep_plan_meals m
		JOIN mealprep_plan_days d ON d.id = m.day_id
		WHERE d.plan_id = ?
		ORDER BY m.position`, planID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var dayID int64
		var meal app.PlanMeal
		var recipeID sql.NullInt64
		var placeholder sql.NullString
		if err := rows.Scan(&dayID, &meal.MealTypeID, &recipeID, &placeholder, &meal.Servings); err != nil {
			return err
		}
		if recipeID.Valid {
			id := domain.RecipeID(recipeID.Int64)
			meal.RecipeID = &id
		}
		meal.PlaceholderName = placeholder.String
		day := &days[dayIndex[dayID]]
		day.Meals = append(day.Meals, meal)
	}
	return rows.Err()
}

func readCookOrder(ctx context.Context, tx *sql.Tx, planID int64) ([]domain.RecipeID, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT recipe_id FROM mealprep_cook_order WHERE plan_id = ? ORDER BY position`, planID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	order := []domain.RecipeID{}
	for rows.Next() {
		var id domain.RecipeID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		order = append(order, id)
	}
	return order, rows.Err()
}

// readRecipes takes the ids as a JSON array, so that any number of them binds as
// one parameter.
func readRecipes(ctx context.Context, tx *sql.Tx, ids string) ([]domain.Recipe, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, name, servings,
			override_calories, override_protein, override_carbs, override_fat, description
		FROM mealprep_recipes
		WHERE id IN (SELECT value FROM json_each(?))`, ids)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	recipes := []domain.Recipe{}
	for rows.Next() {
		var r domain.Recipe
		var override nullMacros
		err := rows.Scan(&r.ID, &r.Name, &r.Servings,
			&override.Calories, &override.Protein, &override.Carbs, &override.Fat, &r.Description)
		if err != nil {
			return nil, err
		}
		r.MacroOverride = override.macros()
		recipes = append(recipes, r)
	}
	return recipes, rows.Err()
}

func readIngredients(ctx context.Context, tx *sql.Tx, ids string, recipes []domain.Recipe) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT recipe_id, amount, unit, name, food_id
		FROM mealprep_ingredients
		WHERE recipe_id IN (SELECT value FROM json_each(?))
		ORDER BY position`, ids)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	byID := make(map[domain.RecipeID]*domain.Recipe, len(recipes))
	for i := range recipes {
		byID[recipes[i].ID] = &recipes[i]
	}
	for rows.Next() {
		var id domain.RecipeID
		var ingredient domain.Ingredient
		var unit sql.NullString
		var food sql.NullInt64
		if err := rows.Scan(&id, &ingredient.Amount, &unit, &ingredient.Name, &food); err != nil {
			return err
		}
		ingredient.Unit = unit.String
		ingredient.Food = foodLink(food)
		byID[id].Ingredients = append(byID[id].Ingredients, ingredient)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_ = rows.Close()
	lists := make([][]domain.Ingredient, 0, len(recipes))
	for _, recipe := range recipes {
		lists = append(lists, recipe.Ingredients)
	}
	return attachFoods(ctx, tx, lists...)
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}
