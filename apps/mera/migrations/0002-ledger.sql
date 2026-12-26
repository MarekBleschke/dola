-- The tables of Budżet and Salda start with their module's name. Renaming a table rewrites
-- the triggers, indexes and view that name it, with quoted names that differ from
-- schema.sql, so they are dropped first and created again as schema.sql has them.
DROP TRIGGER link_inserted_contribution;
DROP TRIGGER link_new_recording;
DROP TRIGGER clear_recorded_destination;
DROP INDEX recorded_destinations_by_item;
DROP VIEW skarbonka_holding_periods;

ALTER TABLE snapshot_items RENAME TO ledger_snapshot_items;
ALTER TABLE snapshot_values RENAME TO ledger_snapshot_values;
ALTER TABLE confirmed_snapshot_suggestions RENAME TO ledger_confirmed_snapshot_suggestions;
ALTER TABLE skarbonka_holdings RENAME TO ledger_skarbonka_holdings;
ALTER TABLE finished_months RENAME TO ledger_finished_months;
ALTER TABLE reviewed_balances RENAME TO ledger_reviewed_balances;
ALTER TABLE reconciliation_notes RENAME TO ledger_reconciliation_notes;
ALTER TABLE budget_entries RENAME TO ledger_budget_entries;
ALTER TABLE budget_rules RENAME TO ledger_budget_rules;
ALTER TABLE budget_retirements RENAME TO ledger_budget_retirements;
ALTER TABLE budget_amounts RENAME TO ledger_budget_amounts;
ALTER TABLE contribution_links RENAME TO ledger_contribution_links;
ALTER TABLE recorded_destinations RENAME TO ledger_recorded_destinations;
-- The ledger owns which entries were imported: they outlive the importer.
ALTER TABLE history_budget_entries RENAME TO ledger_imported_entries;

-- It also owns which months the Excel history has totals of Salda for, which was read from
-- the importer's evidence until now.
CREATE TABLE ledger_excel_total_months (
	month TEXT PRIMARY KEY NOT NULL
) STRICT;
INSERT INTO ledger_excel_total_months (month)
SELECT DISTINCT month FROM history_imports
WHERE section = 'total' AND json_extract(evidence, '$.section') = 'snapshot'
	AND json_extract(evidence, '$.value.display') IS NOT NULL;

CREATE VIEW ledger_skarbonka_holding_periods AS
	WITH versions AS (
		SELECT fund_id, effective_from, holdings FROM ledger_skarbonka_holdings
		UNION ALL
		SELECT item.id, item.active_from, CASE WHEN item.account_id IS NULL THEN '[]' ELSE json_array(item.account_id) END
		FROM ledger_snapshot_items AS item WHERE item.kind = 'fund' AND NOT EXISTS (
			SELECT 1 FROM ledger_skarbonka_holdings WHERE fund_id = item.id AND effective_from = item.active_from
		)
	), periods AS (
		SELECT fund_id, effective_from, holdings,
			lead(effective_from, 1, '9999-13') OVER (PARTITION BY fund_id ORDER BY effective_from) AS next_month
		FROM versions
	)
	SELECT fund_id, effective_from, holdings, min(next_month, coalesce(item.retired_from, '9999-13')) AS until
	FROM periods JOIN ledger_snapshot_items AS item ON item.id = fund_id
	WHERE item.retired_from IS NULL OR effective_from < item.retired_from;
CREATE INDEX ledger_recorded_destinations_by_item ON ledger_recorded_destinations(destination_id, month);
CREATE TRIGGER ledger_link_inserted_contribution
AFTER INSERT ON ledger_budget_amounts WHEN NEW.recorded_amount_grosz IS NOT NULL
BEGIN
	INSERT INTO ledger_recorded_destinations (entry_id, month, destination_id)
	VALUES (NEW.entry_id, NEW.month, (
		SELECT destination_id FROM ledger_contribution_links
		WHERE entry_id = NEW.entry_id AND effective_from <= NEW.month
			AND (entry_id NOT IN (SELECT entry_id FROM ledger_imported_entries) OR effective_from = NEW.month)
		ORDER BY effective_from DESC LIMIT 1
	));
END;
CREATE TRIGGER ledger_link_new_recording
AFTER UPDATE OF recorded_amount_grosz ON ledger_budget_amounts
WHEN OLD.recorded_amount_grosz IS NULL AND NEW.recorded_amount_grosz IS NOT NULL
BEGIN
	INSERT INTO ledger_recorded_destinations (entry_id, month, destination_id)
	VALUES (NEW.entry_id, NEW.month, (
		SELECT destination_id FROM ledger_contribution_links
		WHERE entry_id = NEW.entry_id AND effective_from <= NEW.month
			AND (entry_id NOT IN (SELECT entry_id FROM ledger_imported_entries) OR effective_from = NEW.month)
		ORDER BY effective_from DESC LIMIT 1
	));
END;
CREATE TRIGGER ledger_clear_recorded_destination
AFTER UPDATE OF recorded_amount_grosz ON ledger_budget_amounts WHEN NEW.recorded_amount_grosz IS NULL
BEGIN
	DELETE FROM ledger_recorded_destinations WHERE entry_id = NEW.entry_id AND month = NEW.month;
END;
