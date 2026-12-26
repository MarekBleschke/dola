package app

import (
	"context"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

// CopyDay copies every entry on from onto date, each in its own meal type,
// after what is already there, and returns date's day. The copies hold the
// entries' own values, whatever their foods and recipes are now.
func (d *Days) CopyDay(ctx context.Context, date, from string) (domain.Day, error) {
	target, source, err := copyDates(date, from)
	if err != nil {
		return domain.Day{}, err
	}
	if target == source {
		return domain.Day{}, invalid("date", "Choose another date.")
	}
	entries, err := d.entries.EntriesOn(ctx, source)
	if err != nil {
		return domain.Day{}, err
	}
	copies := make([]domain.Entry, 0, len(entries))
	for _, entry := range entries {
		copies = append(copies, entry.CopyTo(target, entry.MealTypeID))
	}
	return d.addCopies(ctx, target, copies)
}

// CopyMeal copies the entries of fromMealType on from into mealType on date,
// as CopyDay does. The date or the meal type may be the same, but not both.
func (d *Days) CopyMeal(ctx context.Context, date string, mealType domain.MealTypeID, from string, fromMealType domain.MealTypeID) (domain.Day, error) {
	target, source, err := copyDates(date, from)
	if err != nil {
		return domain.Day{}, err
	}
	if target == source && mealType == fromMealType {
		return domain.Day{}, invalid("date", "Choose another date or meal type.")
	}
	entries, err := d.entries.EntriesOn(ctx, source)
	if err != nil {
		return domain.Day{}, err
	}
	copies := []domain.Entry{}
	for _, entry := range entries {
		if entry.MealTypeID == fromMealType {
			copies = append(copies, entry.CopyTo(target, mealType))
		}
	}
	return d.addCopies(ctx, target, copies)
}

func copyDates(date, from string) (target, source domain.Date, err error) {
	if target, err = domain.ParseDate(date); err != nil {
		return "", "", ErrInvalidDate
	}
	if source, err = domain.ParseDate(from); err != nil {
		return "", "", invalid("fromDate", "Use a calendar date written as YYYY-MM-DD.")
	}
	return target, source, nil
}

func (d *Days) addCopies(ctx context.Context, date domain.Date, copies []domain.Entry) (domain.Day, error) {
	if len(copies) == 0 {
		return domain.Day{}, invalid("fromDate", "There is nothing to copy.")
	}
	if err := d.entries.AddEntries(ctx, copies); err != nil {
		return domain.Day{}, mealTypeGone(err)
	}
	return d.assemble(ctx, date)
}
