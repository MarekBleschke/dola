package app

import (
	"context"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// CopyDay copies every entry on from onto date, each in its own meal type,
// after what is already there, and returns date's day. The copies hold the
// entries' own values, whatever their foods and recipes are now.
func (d *Days) CopyDay(ctx context.Context, key requestkeys.Key, date, from string) (domain.Day, error) {
	asked := struct{ From string }{from}
	return d.addOnce(ctx, key, "copy-intake-day", date, asked, func(ctx context.Context, target domain.Date) ([]domain.Entry, error) {
		source, err := copySource(from)
		if err != nil {
			return nil, err
		}
		if target == source {
			return nil, invalid("date", "Choose another date.")
		}
		entries, err := d.entries.EntriesOn(ctx, source)
		if err != nil {
			return nil, err
		}
		copies := make([]domain.Entry, 0, len(entries))
		for _, entry := range entries {
			copies = append(copies, entry.CopyTo(target, entry.MealTypeID))
		}
		return d.addCopies(ctx, copies)
	})
}

// CopyMeal copies the entries of fromMealType on from into mealType on date,
// as CopyDay does. The date or the meal type may be the same, but not both.
func (d *Days) CopyMeal(ctx context.Context, key requestkeys.Key, date string, mealType domain.MealTypeID, from string, fromMealType domain.MealTypeID) (domain.Day, error) {
	asked := struct {
		MealType     domain.MealTypeID
		From         string
		FromMealType domain.MealTypeID
	}{mealType, from, fromMealType}
	return d.addOnce(ctx, key, "copy-intake-meal", date, asked, func(ctx context.Context, target domain.Date) ([]domain.Entry, error) {
		source, err := copySource(from)
		if err != nil {
			return nil, err
		}
		if target == source && mealType == fromMealType {
			return nil, invalid("date", "Choose another date or meal type.")
		}
		entries, err := d.entries.EntriesOn(ctx, source)
		if err != nil {
			return nil, err
		}
		copies := []domain.Entry{}
		for _, entry := range entries {
			if entry.MealTypeID == fromMealType {
				copies = append(copies, entry.CopyTo(target, mealType))
			}
		}
		return d.addCopies(ctx, copies)
	})
}

func copySource(from string) (domain.Date, error) {
	source, err := domain.ParseDate(from)
	if err != nil {
		return "", invalid("fromDate", "Use a calendar date written as YYYY-MM-DD.")
	}
	return source, nil
}

func (d *Days) addCopies(ctx context.Context, copies []domain.Entry) ([]domain.Entry, error) {
	if len(copies) == 0 {
		return nil, invalid("fromDate", "There is nothing to copy.")
	}
	return d.addAll(ctx, copies)
}
