package app

import (
	"context"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// InvalidGoalError rejects a Daily goal, listing every problem in it.
// Locations are the submitted fields, such as sameEveryDay.calories.
type InvalidGoalError struct {
	Problems []diagnostics.Diagnostic[string]
}

func (e *InvalidGoalError) Error() string {
	return fmt.Sprintf("invalid daily goal: %d problems", len(e.Problems))
}

// GoalStore is the storage port for Daily goals.
type GoalStore interface {
	// ListGoals returns every version, earliest start first, never nil.
	ListGoals(ctx context.Context) ([]domain.GoalVersion, error)
	// SetGoal stores a version, replacing the one starting on the same date.
	SetGoal(ctx context.Context, version domain.GoalVersion) error
	// OneDayGoal returns the goal set for date alone, nil when there is none.
	OneDayGoal(ctx context.Context, date domain.Date) (*domain.Macros, error)
	// OneDayGoalsBetween returns the one-day goals of the dates from from to to,
	// both included, by date.
	OneDayGoalsBetween(ctx context.Context, from, to domain.Date) (map[domain.Date]domain.Macros, error)
	// SetOneDayGoal stores the goal of date alone, replacing the one it has.
	SetOneDayGoal(ctx context.Context, date domain.Date, goal domain.Macros) error
	// RemoveOneDayGoal deletes the goal of date alone; a date with none is left
	// as it is.
	RemoveOneDayGoal(ctx context.Context, date domain.Date) error
	// Tolerances returns those set, nil when none are.
	Tolerances(ctx context.Context) (*domain.Tolerances, error)
	// SetTolerances stores them, replacing those set before.
	SetTolerances(ctx context.Context, tolerances domain.Tolerances) error
}

// Goals holds the use cases for the regular Daily goal and its tolerances.
// Those for one-day goals are in Days.
type Goals struct {
	store GoalStore
}

// NewGoals returns the Daily goal use cases.
func NewGoals(store GoalStore) *Goals {
	return &Goals{store: store}
}

// List returns every goal version, earliest start first.
func (g *Goals) List(ctx context.Context) ([]domain.GoalVersion, error) {
	return g.store.ListGoals(ctx)
}

// Set checks a goal and makes it the version starting on start, creating or
// replacing it. It returns every version.
func (g *Goals) Set(ctx context.Context, start string, goal domain.RegularGoal) ([]domain.GoalVersion, error) {
	date, err := domain.ParseDate(start)
	if err != nil {
		return nil, ErrInvalidDate
	}
	if report := goal.Validate(); report.HasErrors() {
		return nil, &InvalidGoalError{Problems: report.Errors()}
	}
	if err := g.store.SetGoal(ctx, domain.GoalVersion{Start: date, Goal: goal}); err != nil {
		return nil, err
	}
	return g.store.ListGoals(ctx)
}

// Tolerances returns those set, or the defaults.
func (g *Goals) Tolerances(ctx context.Context) (domain.Tolerances, error) {
	return currentTolerances(ctx, g.store)
}

// currentTolerances are those set, or the defaults.
func currentTolerances(ctx context.Context, store GoalStore) (domain.Tolerances, error) {
	set, err := store.Tolerances(ctx)
	if err != nil || set == nil {
		return domain.DefaultTolerances, err
	}
	return *set, nil
}

// SetTolerances checks and stores the tolerances, and returns them.
func (g *Goals) SetTolerances(ctx context.Context, tolerances domain.Tolerances) (domain.Tolerances, error) {
	if report := tolerances.Validate(); report.HasErrors() {
		return domain.Tolerances{}, &InvalidGoalError{Problems: report.Errors()}
	}
	if err := g.store.SetTolerances(ctx, tolerances); err != nil {
		return domain.Tolerances{}, err
	}
	return tolerances, nil
}
