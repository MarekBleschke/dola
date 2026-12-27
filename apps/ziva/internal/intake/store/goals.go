package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

// everyDay is the weekday column of a goal that is the same every day. A goal
// by weekday has a row for each of 1 (Monday) to 7 (Sunday).
const everyDay = 0

// Goals keeps the regular Daily goal's versions and the one-day goals in SQLite.
type Goals struct {
	db *sql.DB
}

// NewGoals returns the goal store over db.
func NewGoals(db *sql.DB) *Goals {
	return &Goals{db: db}
}

// ListGoals returns every version, earliest start first.
func (s *Goals) ListGoals(ctx context.Context) ([]domain.GoalVersion, error) {
	rows, err := connection(ctx, s.db).QueryContext(ctx, `
		SELECT start_date, weekday, calories, protein, carbs, fat FROM intake_daily_goals ORDER BY start_date, weekday`)
	if err != nil {
		return nil, fmt.Errorf("listing daily goals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	versions := []domain.GoalVersion{}
	for rows.Next() {
		var start domain.Date
		var weekday int
		var goal domain.Macros
		if err := rows.Scan(&start, &weekday, &goal.Calories, &goal.Protein, &goal.Carbs, &goal.Fat); err != nil {
			return nil, fmt.Errorf("reading a daily goal: %w", err)
		}
		if weekday == everyDay {
			versions = append(versions, domain.GoalVersion{Start: start, Goal: domain.RegularGoal{SameEveryDay: &goal}})
			continue
		}
		if len(versions) == 0 || versions[len(versions)-1].Start != start {
			versions = append(versions, domain.GoalVersion{Start: start, Goal: domain.RegularGoal{ByWeekday: &domain.Week{}}})
		}
		versions[len(versions)-1].Goal.ByWeekday[weekday-1] = goal
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing daily goals: %w", err)
	}
	return versions, nil
}

// SetGoal stores a version, replacing the one that starts on the same date.
func (s *Goals) SetGoal(ctx context.Context, v domain.GoalVersion) error {
	if err := s.setGoal(ctx, v); err != nil {
		return fmt.Errorf("setting the daily goal from %s: %w", v.Start, err)
	}
	return nil
}

func (s *Goals) setGoal(ctx context.Context, v domain.GoalVersion) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM intake_daily_goals WHERE start_date = ?`, v.Start); err != nil {
		return err
	}
	insert := func(weekday int, goal domain.Macros) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO intake_daily_goals (start_date, weekday, calories, protein, carbs, fat) VALUES (?, ?, ?, ?, ?, ?)`,
			v.Start, weekday, goal.Calories, goal.Protein, goal.Carbs, goal.Fat)
		return err
	}
	if v.Goal.ByWeekday != nil {
		for i, goal := range v.Goal.ByWeekday {
			if err := insert(i+1, goal); err != nil {
				return err
			}
		}
	} else if err := insert(everyDay, *v.Goal.SameEveryDay); err != nil {
		return err
	}
	return tx.Commit()
}

// OneDayGoal returns the goal set for date alone, nil when there is none.
func (s *Goals) OneDayGoal(ctx context.Context, date domain.Date) (*domain.Macros, error) {
	var goal domain.Macros
	err := connection(ctx, s.db).QueryRowContext(ctx, `SELECT calories, protein, carbs, fat FROM intake_one_day_goals WHERE date = ?`, date).
		Scan(&goal.Calories, &goal.Protein, &goal.Carbs, &goal.Fat)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the one-day goal of %s: %w", date, err)
	}
	return &goal, nil
}

// OneDayGoalsBetween returns the one-day goals of the dates from from to to.
func (s *Goals) OneDayGoalsBetween(ctx context.Context, from, to domain.Date) (map[domain.Date]domain.Macros, error) {
	rows, err := connection(ctx, s.db).QueryContext(ctx, `
		SELECT date, calories, protein, carbs, fat FROM intake_one_day_goals WHERE date BETWEEN ? AND ?`, from, to)
	if err != nil {
		return nil, fmt.Errorf("reading the one-day goals from %s to %s: %w", from, to, err)
	}
	defer func() { _ = rows.Close() }()
	goals := map[domain.Date]domain.Macros{}
	for rows.Next() {
		var date domain.Date
		var goal domain.Macros
		if err := rows.Scan(&date, &goal.Calories, &goal.Protein, &goal.Carbs, &goal.Fat); err != nil {
			return nil, fmt.Errorf("reading a one-day goal: %w", err)
		}
		goals[date] = goal
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the one-day goals from %s to %s: %w", from, to, err)
	}
	return goals, nil
}

// SetOneDayGoal stores the goal of date alone, replacing the one it has.
func (s *Goals) SetOneDayGoal(ctx context.Context, date domain.Date, goal domain.Macros) error {
	_, err := connection(ctx, s.db).ExecContext(ctx, `
		INSERT INTO intake_one_day_goals (date, calories, protein, carbs, fat) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (date) DO UPDATE SET
			calories = excluded.calories, protein = excluded.protein, carbs = excluded.carbs, fat = excluded.fat`,
		date, goal.Calories, goal.Protein, goal.Carbs, goal.Fat)
	if err != nil {
		return fmt.Errorf("setting the one-day goal of %s: %w", date, err)
	}
	return nil
}

// RemoveOneDayGoal deletes the goal of date alone. A date with none is left as
// it is.
func (s *Goals) RemoveOneDayGoal(ctx context.Context, date domain.Date) error {
	if _, err := connection(ctx, s.db).ExecContext(ctx, `DELETE FROM intake_one_day_goals WHERE date = ?`, date); err != nil {
		return fmt.Errorf("removing the one-day goal of %s: %w", date, err)
	}
	return nil
}

// Tolerances returns those set, nil when none are.
func (s *Goals) Tolerances(ctx context.Context) (*domain.Tolerances, error) {
	var t domain.Tolerances
	err := connection(ctx, s.db).QueryRowContext(ctx, `SELECT calories_percent, protein_grams, fat_grams FROM intake_goal_tolerances`).
		Scan(&t.CaloriesPercent, &t.ProteinGrams, &t.FatGrams)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the goal tolerances: %w", err)
	}
	return &t, nil
}

// SetTolerances stores them in the table's one row.
func (s *Goals) SetTolerances(ctx context.Context, t domain.Tolerances) error {
	_, err := connection(ctx, s.db).ExecContext(ctx, `
		INSERT INTO intake_goal_tolerances (id, calories_percent, protein_grams, fat_grams) VALUES (1, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			calories_percent = excluded.calories_percent, protein_grams = excluded.protein_grams, fat_grams = excluded.fat_grams`,
		t.CaloriesPercent, t.ProteinGrams, t.FatGrams)
	if err != nil {
		return fmt.Errorf("setting the goal tolerances: %w", err)
	}
	return nil
}
