package app

import (
	"context"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// InvalidRangeError refuses a range of dates, listing what is wrong with it.
type InvalidRangeError struct {
	Problems []diagnostics.Diagnostic[string]
}

func (e *InvalidRangeError) Error() string {
	return fmt.Sprintf("invalid range of dates: %d problems", len(e.Problems))
}

// Range returns the intake day of every date from from to to, both included,
// also those with nothing on them. It reads the storage as often for a long
// range as for a short one.
func (d *Days) Range(ctx context.Context, from, to string) ([]domain.Day, error) {
	first, err := domain.ParseDate(from)
	if err != nil {
		return nil, ErrInvalidDate
	}
	last, err := domain.ParseDate(to)
	if err != nil {
		return nil, ErrInvalidDate
	}
	dates, report := domain.DateRange(first, last)
	if report.HasErrors() {
		return nil, &InvalidRangeError{Problems: report.Errors()}
	}
	mealTypes, err := d.mealTypes.ListMealTypes(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := d.entries.EntriesBetween(ctx, first, last)
	if err != nil {
		return nil, err
	}
	versions, err := d.goals.ListGoals(ctx)
	if err != nil {
		return nil, err
	}
	oneDay, err := d.goals.OneDayGoalsBetween(ctx, first, last)
	if err != nil {
		return nil, err
	}
	tolerances, err := currentTolerances(ctx, d.goals)
	if err != nil {
		return nil, err
	}
	onDate := map[domain.Date][]domain.Entry{}
	for _, entry := range entries {
		onDate[entry.Date] = append(onDate[entry.Date], entry)
	}
	days := make([]domain.Day, 0, len(dates))
	for _, date := range dates {
		var goal *domain.Macros
		if set, ok := oneDay[date]; ok {
			goal = &set
		}
		days = append(days, domain.AssembleDay(date, mealTypes, onDate[date]).WithGoal(versions, goal, tolerances))
	}
	return days, nil
}
