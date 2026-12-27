package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

// MealTypes keeps the meal-type list in SQLite.
type MealTypes struct {
	db *sql.DB
}

// NewMealTypes returns the meal-type store over db.
func NewMealTypes(db *sql.DB) *MealTypes {
	return &MealTypes{db: db}
}

// ListMealTypes returns every meal type in list order, with its meal count, which
// takes in the intake entries of the type as well as plan meals.
func (s *MealTypes) ListMealTypes(ctx context.Context) ([]app.MealType, error) {
	rows, err := connection(ctx, s.db).QueryContext(ctx, `
		SELECT t.id, t.name,
			(SELECT count(*) FROM mealprep_plan_meals m WHERE m.meal_type_id = t.id) +
			(SELECT count(*) FROM intake_entries e WHERE e.meal_type_id = t.id)
		FROM mealprep_meal_types t
		ORDER BY t.position`)
	if err != nil {
		return nil, fmt.Errorf("listing meal types: %w", err)
	}
	defer func() { _ = rows.Close() }()

	mealTypes := []app.MealType{}
	for rows.Next() {
		var mealType app.MealType
		if err := rows.Scan(&mealType.ID, &mealType.Name, &mealType.MealCount); err != nil {
			return nil, fmt.Errorf("reading a meal type: %w", err)
		}
		mealTypes = append(mealTypes, mealType)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing meal types: %w", err)
	}
	return mealTypes, nil
}

// AddMealType puts a meal type at the end of the list.
func (s *MealTypes) AddMealType(ctx context.Context, name string) (app.MealType, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO mealprep_meal_types (name, position)
		SELECT ?, coalesce(max(position), 0) + 1 FROM mealprep_meal_types
		RETURNING id`, name).Scan(&id)
	if isUniqueViolation(err) {
		return app.MealType{}, app.ErrMealTypeNameTaken
	}
	if err != nil {
		return app.MealType{}, fmt.Errorf("adding a meal type: %w", err)
	}
	return app.MealType{ID: id, Name: name}, nil
}

// RenameMealType changes a meal type's name. Meals hold its id, so they follow.
func (s *MealTypes) RenameMealType(ctx context.Context, id int64, name string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE mealprep_meal_types SET name = ? WHERE id = ?`, name, id)
	if isUniqueViolation(err) {
		return app.ErrMealTypeNameTaken
	}
	if err != nil {
		return fmt.Errorf("renaming a meal type: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("renaming a meal type: %w", err)
	}
	if changed == 0 {
		return app.ErrMealTypeNotFound
	}
	return nil
}

// ReorderMealTypes numbers the list in the order of ids, in one transaction.
func (s *MealTypes) ReorderMealTypes(ctx context.Context, ids []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("reordering meal types: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for i, id := range ids {
		result, err := tx.ExecContext(ctx, `UPDATE mealprep_meal_types SET position = ? WHERE id = ?`, i+1, id)
		if err != nil {
			return fmt.Errorf("reordering meal types: %w", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("reordering meal types: %w", err)
		}
		if changed == 0 {
			return app.ErrMealTypeOrderInvalid
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("reordering meal types: %w", err)
	}
	return nil
}

// DeleteMealType moves the meals, if it was given a type to move them to, and
// removes the meal type, in one transaction. The foreign keys are what refuse a
// target that's gone and meals left behind, and the delete itself counts what's left,
// so nothing can slip in between a check and the write.
func (s *MealTypes) DeleteMealType(ctx context.Context, id int64, reassignTo *int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("deleting meal type %d: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }()
	if reassignTo != nil {
		if err := moveMeals(ctx, tx, id, *reassignTo); err != nil {
			return err
		}
	}
	// One statement, so that two deletes at once can't each count the other's type.
	result, err := tx.ExecContext(ctx, `
		DELETE FROM mealprep_meal_types
		WHERE id = ? AND (SELECT count(*) FROM mealprep_meal_types) > 1`, id)
	if isForeignKeyViolation(err) {
		return inUse(ctx, tx, id)
	}
	if err != nil {
		return fmt.Errorf("deleting meal type %d: %w", id, err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("deleting meal type %d: %w", id, err)
	}
	if deleted == 0 {
		return notDeleted(ctx, tx, id)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("deleting meal type %d: %w", id, err)
	}
	return nil
}

// notDeleted says why a delete took no row: the type is gone, or it's the last one.
func notDeleted(ctx context.Context, tx *sql.Tx, id int64) error {
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mealprep_meal_types WHERE id = ?)`, id).Scan(&exists)
	if err != nil {
		return fmt.Errorf("looking for meal type %d: %w", id, err)
	}
	if exists {
		return app.ErrMealTypeIsLast
	}
	return app.ErrMealTypeNotFound
}

// moveMeals gives the meals and intake entries of one type another type. Their plans' documents change,
// so those plans move on a revision first, while the meals still show which they are.
func moveMeals(ctx context.Context, tx *sql.Tx, from, to int64) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE mealprep_plans SET revision = revision + 1
		WHERE id IN (
			SELECT d.plan_id
			FROM mealprep_plan_meals m
			JOIN mealprep_plan_days d ON d.id = m.day_id
			WHERE m.meal_type_id = ?)`, from)
	if err != nil {
		return fmt.Errorf("moving meals to meal type %d: %w", to, err)
	}
	for _, moving := range []string{
		`UPDATE mealprep_plan_meals SET meal_type_id = ? WHERE meal_type_id = ?`,
		`UPDATE intake_entries SET meal_type_id = ? WHERE meal_type_id = ?`,
	} {
		_, err = tx.ExecContext(ctx, moving, to, from)
		if isForeignKeyViolation(err) {
			return app.ErrMealTypeReassignInvalid
		}
		if err != nil {
			return fmt.Errorf("moving meals to meal type %d: %w", to, err)
		}
	}
	return nil
}

func inUse(ctx context.Context, tx *sql.Tx, id int64) error {
	var count int
	err := tx.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM mealprep_plan_meals WHERE meal_type_id = ?1) +
			(SELECT count(*) FROM intake_entries WHERE meal_type_id = ?1)`, id).Scan(&count)
	if err != nil {
		return fmt.Errorf("counting the meals of meal type %d: %w", id, err)
	}
	return &app.MealTypeInUseError{MealCount: count}
}

func isUniqueViolation(err error) bool {
	var failure *sqlite.Error
	return errors.As(err, &failure) && failure.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
}

// isForeignKeyViolation also takes the code of a trigger failure, because that is
// how SQLite reports ON DELETE RESTRICT. The schema has no triggers of its own.
func isForeignKeyViolation(err error) bool {
	var failure *sqlite.Error
	if !errors.As(err, &failure) {
		return false
	}
	return failure.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY || failure.Code() == sqlite3.SQLITE_CONSTRAINT_TRIGGER
}
