package store

import (
	"context"
	"database/sql"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

// BudgetEntries returns every entry in their order, with its rules and destinations.
func (s *Store) BudgetEntries(ctx context.Context) (domain.BudgetEntries, error) {
	entries, err := database.QueryAll(ctx, s.db, "budget entries", func(rows *sql.Rows) (entry domain.BudgetEntry, err error) {
		err = rows.Scan(&entry.ID, &entry.Name, &entry.Direction, &entry.ActiveFrom, &entry.RetiredFrom, &entry.Imported, &entry.Position)
		return entry, err
	}, `
		SELECT entry.id, entry.name, entry.direction, entry.active_from, retired.month, imported.entry_id IS NOT NULL, entry.position
		FROM ledger_budget_entries entry
		LEFT JOIN ledger_budget_retirements retired ON retired.entry_id = entry.id
		LEFT JOIN ledger_imported_entries imported ON imported.entry_id = entry.id
		ORDER BY entry.position, entry.rowid`)
	if err != nil {
		return nil, err
	}
	at := make(map[string]int, len(entries))
	for i, entry := range entries {
		at[entry.ID] = i
	}
	_, err = database.QueryAll(ctx, s.db, "budget rules", func(rows *sql.Rows) (rule domain.DatedRule, err error) {
		var id string
		err = rows.Scan(&id, &rule.From, &rule.Kind, &rule.DefaultAmountGrosz, &rule.Payday)
		if err == nil {
			entries[at[id]].Rules = append(entries[at[id]].Rules, rule)
		}
		return rule, err
	}, `SELECT entry_id, effective_from, kind, default_amount_grosz, payday FROM ledger_budget_rules ORDER BY entry_id, effective_from`)
	if err != nil {
		return nil, err
	}
	_, err = database.QueryAll(ctx, s.db, "contribution destinations", func(rows *sql.Rows) (destination domain.DatedDestination, err error) {
		var id string
		err = rows.Scan(&id, &destination.From, &destination.ItemID)
		if err == nil {
			entries[at[id]].Destinations = append(entries[at[id]].Destinations, destination)
		}
		return destination, err
	}, `SELECT entry_id, effective_from, destination_id FROM ledger_contribution_links ORDER BY entry_id, effective_from`)
	return entries, err
}

// EntryAmounts returns a month's amounts by entry ID.
func (s *Store) EntryAmounts(ctx context.Context, month string) (map[string]domain.EntryAmounts, error) {
	amounts := map[string]domain.EntryAmounts{}
	_, err := database.QueryAll(ctx, s.db, "budget amounts", func(rows *sql.Rows) (row domain.EntryAmounts, err error) {
		var id string
		err = rows.Scan(&id, &row.PlannedOverrideGrosz, &row.RecordedAmountGrosz, &row.RecordedDestinationID)
		amounts[id] = row
		return row, err
	}, `
		SELECT entry_id, planned_override_grosz, recorded_amount_grosz, destination_id
		FROM ledger_budget_amounts LEFT JOIN ledger_recorded_destinations USING (entry_id, month) WHERE month = ?`, month)
	return amounts, err
}

// HasAmountsAfter reports whether a month after month has a planned or recorded amount.
func (s *Store) HasAmountsAfter(ctx context.Context, entryID, month string) (has bool, err error) {
	err = read(ctx, s.db, "later budget amounts", []any{&has}, `
		SELECT EXISTS (SELECT 1 FROM ledger_budget_amounts WHERE entry_id = ? AND month > ?
			AND (recorded_amount_grosz IS NOT NULL OR planned_override_grosz IS NOT NULL))`, entryID, month)
	return has, err
}

// RecordedMonths returns the months that have a recorded amount for an entry, in order.
func (s *Store) RecordedMonths(ctx context.Context, entryID string) ([]string, error) {
	return database.QueryAll(ctx, s.db, "recorded months", func(rows *sql.Rows) (month string, err error) {
		err = rows.Scan(&month)
		return month, err
	}, `SELECT month FROM ledger_budget_amounts WHERE entry_id = ? AND recorded_amount_grosz IS NOT NULL ORDER BY month`, entryID)
}

// AddEntry puts an entry after every other one, with its rules and destinations.
func (s *Store) AddEntry(ctx context.Context, entry domain.BudgetEntry) error {
	return atOnce(ctx, s.db, func(ctx context.Context) error {
		if err := database.Exec(ctx, s.db, "adding a budget entry", `
			INSERT INTO ledger_budget_entries (id, name, active_from, direction, position)
			VALUES (?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM ledger_budget_entries))`,
			entry.ID, entry.Name, entry.ActiveFrom, entry.Direction); err != nil {
			return err
		}
		for _, rule := range entry.Rules {
			if err := s.SaveRule(ctx, entry.ID, rule); err != nil {
				return err
			}
		}
		for _, destination := range entry.Destinations {
			if err := s.SaveDestination(ctx, entry.ID, destination); err != nil {
				return err
			}
		}
		return nil
	})
}

// SaveRule sets the rule that starts in its month.
func (s *Store) SaveRule(ctx context.Context, entryID string, rule domain.DatedRule) error {
	return database.Exec(ctx, s.db, "saving a budget rule", `
		INSERT INTO ledger_budget_rules (entry_id, effective_from, kind, default_amount_grosz, payday) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(entry_id, effective_from) DO UPDATE SET kind = excluded.kind,
			default_amount_grosz = excluded.default_amount_grosz, payday = excluded.payday`,
		entryID, rule.From, rule.Kind, rule.DefaultAmountGrosz, rule.Payday)
}

// RetireEntry retires an entry from a month on.
func (s *Store) RetireEntry(ctx context.Context, entryID, month string) error {
	return database.Exec(ctx, s.db, "retiring a budget entry", `
		INSERT INTO ledger_budget_retirements (entry_id, month) VALUES (?, ?)
		ON CONFLICT(entry_id) DO UPDATE SET month = excluded.month`, entryID, month)
}

// ClearAmounts removes what is planned and recorded for an entry in a month.
func (s *Store) ClearAmounts(ctx context.Context, entryID, month string) error {
	return atOnce(ctx, s.db, func(ctx context.Context) error {
		if err := database.Exec(ctx, s.db, "clearing budget amounts", `
			UPDATE ledger_budget_amounts SET recorded_amount_grosz = NULL, planned_override_grosz = NULL
			WHERE entry_id = ? AND month = ?`, entryID, month); err != nil {
			return err
		}
		return s.forgetRecording(ctx, entryID, month)
	})
}

// forgetRecording removes where an amount went, once it isn't recorded any more.
func (s *Store) forgetRecording(ctx context.Context, entryID, month string) error {
	return database.Exec(ctx, s.db, "clearing a recorded destination",
		`DELETE FROM ledger_recorded_destinations WHERE entry_id = ? AND month = ?`, entryID, month)
}

// SaveOverride sets or clears an entry's planned amount for a month.
func (s *Store) SaveOverride(ctx context.Context, entryID, month string, amountGrosz *int64) error {
	return database.Exec(ctx, s.db, "saving a planned amount", `
		INSERT INTO ledger_budget_amounts (entry_id, month, planned_override_grosz) VALUES (?, ?, ?)
		ON CONFLICT(entry_id, month) DO UPDATE SET planned_override_grosz = excluded.planned_override_grosz`,
		entryID, month, amountGrosz)
}

// SaveRecorded records an amount, or clears it. An amount that was recorded already stays
// where it went, on its day.
func (s *Store) SaveRecorded(ctx context.Context, entryID, month string, amountGrosz *int64, first domain.Recording) error {
	return atOnce(ctx, s.db, func(ctx context.Context) error {
		if err := database.Exec(ctx, s.db, "recording a budget amount", `
			INSERT INTO ledger_budget_amounts (entry_id, month, recorded_amount_grosz) VALUES (?, ?, ?)
			ON CONFLICT(entry_id, month) DO UPDATE SET recorded_amount_grosz = excluded.recorded_amount_grosz`,
			entryID, month, amountGrosz); err != nil {
			return err
		}
		if amountGrosz == nil {
			return s.forgetRecording(ctx, entryID, month)
		}
		return database.Exec(ctx, s.db, "saving a recorded destination", `
			INSERT INTO ledger_recorded_destinations (entry_id, month, destination_id, day, description) VALUES (?, ?, ?, ?, '')
			ON CONFLICT(entry_id, month) DO NOTHING`, entryID, month, first.ItemID, first.Day)
	})
}

// DescribeRecorded sets the day and the description of what an entry contributed in a month.
func (s *Store) DescribeRecorded(ctx context.Context, entryID, month, day, description string) error {
	return database.Exec(ctx, s.db, "describing a recorded contribution",
		`UPDATE ledger_recorded_destinations SET day = ?, description = ? WHERE entry_id = ? AND month = ?`, day, description, entryID, month)
}

// SaveDestination sets the destination that starts in its month.
func (s *Store) SaveDestination(ctx context.Context, entryID string, destination domain.DatedDestination) error {
	return database.Exec(ctx, s.db, "saving a contribution destination", `
		INSERT INTO ledger_contribution_links (entry_id, effective_from, destination_id) VALUES (?, ?, ?)
		ON CONFLICT(entry_id, effective_from) DO UPDATE SET destination_id = excluded.destination_id`,
		entryID, destination.From, destination.ItemID)
}

// MoveRecorded changes where a recorded amount went.
func (s *Store) MoveRecorded(ctx context.Context, entryID, month string, itemID *string) error {
	return database.Exec(ctx, s.db, "moving a recorded contribution",
		`UPDATE ledger_recorded_destinations SET destination_id = ? WHERE entry_id = ? AND month = ?`, itemID, entryID, month)
}

// RenameEntry renames an entry.
func (s *Store) RenameEntry(ctx context.Context, entryID, name string) error {
	return database.Exec(ctx, s.db, "renaming a budget entry", `UPDATE ledger_budget_entries SET name = ? WHERE id = ?`, name, entryID)
}

// SetEntryPlaces moves entries to their places.
func (s *Store) SetEntryPlaces(ctx context.Context, places []domain.Place) error {
	return database.SetPlaces(ctx, s.db, places, "ordering budget entries", `UPDATE ledger_budget_entries SET position = ? WHERE id = ?`)
}
