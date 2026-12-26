package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

// SaldaItems returns every item in their order.
func (s *Store) SaldaItems(ctx context.Context) (domain.SaldaItems, error) {
	return database.QueryAll(ctx, s.db, "Salda items", func(rows *sql.Rows) (item domain.SaldaItem, err error) {
		err = rows.Scan(&item.ID, &item.Name, &item.Kind, &item.ActiveFrom, &item.RetiredFrom, &item.AccountID, &item.Position,
			&item.Target.AmountGrosz, &item.Target.Month, &item.Target.Note)
		return item, err
	}, `SELECT id, name, kind, active_from, retired_from, account_id, position, target_grosz, target_month, note
		FROM ledger_snapshot_items ORDER BY position, name, id`)
}

// HoldingPeriods returns what backs every skarbonka, and when.
func (s *Store) HoldingPeriods(ctx context.Context) (domain.HoldingPeriods, error) {
	return database.QueryAll(ctx, s.db, "skarbonka holdings", func(rows *sql.Rows) (period domain.HoldingPeriod, err error) {
		var holdings string
		if err := rows.Scan(&period.SkarbonkaID, &period.From, &period.Until, &holdings); err != nil {
			return period, err
		}
		return period, json.Unmarshal([]byte(holdings), &period.HoldingIDs)
	}, `SELECT fund_id, effective_from, until, holdings FROM ledger_skarbonka_holding_periods ORDER BY fund_id, effective_from`)
}

// ItemsIn returns the items active in a month in their order, as they are in it.
func (s *Store) ItemsIn(ctx context.Context, month string) ([]domain.Item, error) {
	return database.QueryAll(ctx, s.db, "a month's Salda items", func(rows *sql.Rows) (item domain.Item, err error) {
		var holdings *string
		if err := rows.Scan(&item.ID, &item.Name, &item.Kind, &item.Target.AmountGrosz, &item.Target.Month, &item.Target.Note, &holdings); err != nil {
			return item, err
		}
		if holdings == nil {
			return item, nil
		}
		return item, json.Unmarshal([]byte(*holdings), &item.HoldingIDs)
	}, `
		SELECT item.id, item.name, item.kind, item.target_grosz, item.target_month, item.note, period.holdings
		FROM ledger_snapshot_items AS item
		LEFT JOIN ledger_skarbonka_holding_periods AS period ON period.fund_id = item.id AND period.effective_from <= ?1 AND ?1 < period.until
		WHERE item.active_from <= ?1 AND (item.retired_from IS NULL OR item.retired_from > ?1)
		ORDER BY item.position, item.name, item.id`, month)
}

// HasOnlyExcelTotals reports whether the Excel history has totals of Salda for a month, and
// nothing that was recorded in it since is still there.
func (s *Store) HasOnlyExcelTotals(ctx context.Context, month string) (has bool, err error) {
	err = read(ctx, s.db, "the Excel totals", []any{&has},
		`SELECT EXISTS (
			SELECT 1 FROM ledger_excel_total_months AS excel WHERE month = ?1
				AND NOT EXISTS (
					SELECT 1 FROM ledger_transactions
					WHERE substr(day, 1, 7) = ?1 AND id NOT IN (SELECT value FROM json_each(excel.transaction_ids))
				)
				AND NOT EXISTS (
					SELECT 1 FROM ledger_checked_balances AS checked JOIN ledger_snapshot_items AS item ON item.id = checked.item_id
					WHERE checked.month = ?1 AND (item.retired_from IS NULL OR item.retired_from > ?1)
				)
		)`, month)
	return has, err
}

// Transactions returns every transaction: the contributions from Budżet, and then the others
// in the order they were added.
func (s *Store) Transactions(ctx context.Context) (domain.Transactions, error) {
	contributions, err := database.QueryAll(ctx, s.db, "contributions", func(rows *sql.Rows) (made domain.Transaction, err error) {
		made.Contribution = new(domain.Contribution)
		err = rows.Scan(&made.ItemID, &made.Day, &made.AmountGrosz, &made.Description, &made.Contribution.EntryID, &made.Contribution.EntryName)
		made.ID = made.Contribution.EntryID
		return made, err
	}, `
		SELECT destination_id, day, recorded_amount_grosz, description, entry.id, entry.name
		FROM ledger_recorded_destinations JOIN ledger_budget_amounts USING (entry_id, month)
		JOIN ledger_budget_entries AS entry ON entry.id = entry_id
		WHERE destination_id IS NOT NULL ORDER BY month, entry.position, entry.id`)
	if err != nil {
		return nil, err
	}
	others, err := database.QueryAll(ctx, s.db, "transactions", func(rows *sql.Rows) (made domain.Transaction, err error) {
		err = rows.Scan(&made.ID, &made.ItemID, &made.Day, &made.AmountGrosz, &made.Description, &made.IsOpening,
			&made.Pair.ID, &made.Pair.ItemID, &made.Pair.AmountGrosz)
		return made, err
	}, `
		SELECT made.id, made.item_id, made.day, made.amount_grosz, made.description, made.is_opening,
			coalesce(other.id, ''), coalesce(other.item_id, ''), coalesce(other.amount_grosz, 0)
		FROM ledger_transactions AS made LEFT JOIN ledger_transactions AS other ON other.id = made.pair_id
		ORDER BY made.position`)
	return append(contributions, others...), err
}

// SaveTransaction puts a new transaction after every other one. One that has its ID gets
// the day, amount and description, and keeps its place. Both of a pair have to be saved in one
// transaction.
func (s *Store) SaveTransaction(ctx context.Context, made domain.Transaction) error {
	return database.Exec(ctx, s.db, "saving a transaction", `
		INSERT INTO ledger_transactions (id, item_id, day, amount_grosz, description, is_opening, pair_id, position)
		VALUES (?, ?, ?, ?, ?, ?, nullif(?, ''), (SELECT COALESCE(MAX(position), 0) + 1 FROM ledger_transactions))
		ON CONFLICT(id) DO UPDATE SET day = excluded.day, amount_grosz = excluded.amount_grosz, description = excluded.description`,
		made.ID, made.ItemID, made.Day, made.AmountGrosz, made.Description, made.IsOpening, made.Pair.ID)
}

// DeleteTransaction removes a transaction. Both of a pair have to go in one transaction.
func (s *Store) DeleteTransaction(ctx context.Context, id string) error {
	return database.Exec(ctx, s.db, "deleting a transaction", `DELETE FROM ledger_transactions WHERE id = ?`, id)
}

// FormerNotes returns the notes about a month's typed balances that no transaction could
// take over, by item ID.
func (s *Store) FormerNotes(ctx context.Context, month string) (map[string]string, error) {
	return byID[string](ctx, s.db, "former notes", `SELECT item_id, note FROM ledger_former_notes WHERE month = ?`, month)
}

// CheckedBalances returns the balances that the owner last set for a month, by item ID.
func (s *Store) CheckedBalances(ctx context.Context, month string) (map[string]int64, error) {
	return byID[int64](ctx, s.db, "checked balances", `SELECT item_id, amount_grosz FROM ledger_checked_balances WHERE month = ?`, month)
}

// SaveCheckedBalance keeps the balance that the owner set for a month.
func (s *Store) SaveCheckedBalance(ctx context.Context, itemID, month string, balanceGrosz int64) error {
	return database.Exec(ctx, s.db, "saving a checked balance", `
		INSERT INTO ledger_checked_balances (item_id, month, amount_grosz) VALUES (?, ?, ?)
		ON CONFLICT(month, item_id) DO UPDATE SET amount_grosz = excluded.amount_grosz`, itemID, month, balanceGrosz)
}

// AddItem puts an item after every other one.
func (s *Store) AddItem(ctx context.Context, item domain.SaldaItem) error {
	return database.Exec(ctx, s.db, "adding a Salda item", `
		INSERT INTO ledger_snapshot_items (id, name, kind, active_from, account_id, target_grosz, target_month, note, position)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM ledger_snapshot_items))`,
		item.ID, item.Name, item.Kind, item.ActiveFrom, item.AccountID, item.Target.AmountGrosz, item.Target.Month, item.Target.Note)
}

// SaveHoldings sets what backs a skarbonka from a month on.
func (s *Store) SaveHoldings(ctx context.Context, skarbonkaID, month string, holdingIDs []string) error {
	holdings, err := json.Marshal(holdingIDs)
	if err != nil {
		return fmt.Errorf("encoding skarbonka holdings: %w", err)
	}
	return database.Exec(ctx, s.db, "saving skarbonka holdings", `
		INSERT INTO ledger_skarbonka_holdings (fund_id, effective_from, holdings) VALUES (?, ?, ?)
		ON CONFLICT(fund_id, effective_from) DO UPDATE SET holdings = excluded.holdings`, skarbonkaID, month, string(holdings))
}

// RetireItem retires an item from a month on.
func (s *Store) RetireItem(ctx context.Context, itemID, month string) error {
	return database.Exec(ctx, s.db, "retiring a Salda item", `UPDATE ledger_snapshot_items SET retired_from = ? WHERE id = ?`, month, itemID)
}

// RenameItem renames an item.
func (s *Store) RenameItem(ctx context.Context, itemID, name string) error {
	return database.Exec(ctx, s.db, "renaming a Salda item", `UPDATE ledger_snapshot_items SET name = ? WHERE id = ?`, name, itemID)
}

// SaveTarget sets a skarbonka's target amount, target month and note.
func (s *Store) SaveTarget(ctx context.Context, skarbonkaID string, target domain.Target) error {
	return database.Exec(ctx, s.db, "saving a skarbonka's target",
		`UPDATE ledger_snapshot_items SET target_grosz = ?, target_month = ?, note = ? WHERE id = ?`,
		target.AmountGrosz, target.Month, target.Note, skarbonkaID)
}

// SetItemPlaces moves items to their places.
func (s *Store) SetItemPlaces(ctx context.Context, places []domain.Place) error {
	return database.SetPlaces(ctx, s.db, places, "ordering Salda items", `UPDATE ledger_snapshot_items SET position = ? WHERE id = ?`)
}
