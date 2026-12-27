package app

import (
	"context"
	"errors"
	"math"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// addOnce runs add, which adds entries to date and possibly to later dates, and
// returns the day of date as it then stands. When operation already did this
// under key, for the same date and asked, it adds nothing and returns the day as
// it is now, or requestkeys.ErrResultDeleted once none of those entries is left.
//
// asked is everything else the client sent, in exported fields.
func (d *Days) addOnce(ctx context.Context, key requestkeys.Key, operation, date string, asked any, add func(ctx context.Context, day domain.Date) ([]domain.Entry, error)) (domain.Day, error) {
	day, err := domain.ParseDate(date)
	if err != nil {
		return domain.Day{}, ErrInvalidDate
	}
	return requestkeys.Do(ctx, d.keys, key, requestkeys.Change[domain.Day]{
		Operation: operation,
		Content: struct {
			Date  domain.Date
			Asked any
		}{day, asked},
		Make: func(ctx context.Context) (domain.Day, []int64, error) {
			added, err := add(ctx, day)
			if err != nil {
				return domain.Day{}, nil, err
			}
			ids := make([]int64, 0, len(added))
			for _, entry := range added {
				ids = append(ids, int64(entry.ID))
			}
			after, err := d.assemble(ctx, day)
			return after, ids, err
		},
		Read: func(ctx context.Context, made []int64) (domain.Day, error) {
			left, err := d.anyLeft(ctx, made)
			if err != nil {
				return domain.Day{}, err
			}
			// An empty plan day adds no entry that could be deleted.
			if !left && len(made) > 0 {
				return domain.Day{}, requestkeys.ErrResultDeleted
			}
			return d.assemble(ctx, day)
		},
	})
}

// anyLeft reports whether an entry with one of ids still exists.
func (d *Days) anyLeft(ctx context.Context, ids []int64) (bool, error) {
	for _, id := range ids {
		_, err := d.entries.EntryByID(ctx, domain.EntryID(id))
		if !errors.Is(err, ErrEntryNotFound) {
			return err == nil, err
		}
	}
	return false, nil
}

// addOne stores one entry for addOnce.
func (d *Days) addOne(ctx context.Context, entry domain.Entry) ([]domain.Entry, error) {
	return d.addAll(ctx, []domain.Entry{entry})
}

// addAll stores entries for addOnce, all or none.
func (d *Days) addAll(ctx context.Context, entries []domain.Entry) ([]domain.Entry, error) {
	added, err := d.entries.AddEntries(ctx, entries)
	return added, mealTypeGone(err)
}

// sentNumber is a number as JSON can hold it. The API passes a missing one as
// NaN, which every entry refuses.
func sentNumber(value float64) *float64 {
	if math.IsNaN(value) {
		return nil
	}
	return &value
}
