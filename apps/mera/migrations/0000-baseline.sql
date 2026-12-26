-- The schema as it stood when Mera's numbered migrations began. It never runs on a
-- real database: the replay test starts from it. Don't edit it.

-- The schema version: the number of the last migration applied. Mera stamps it.
CREATE TABLE platform_schema (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	version INTEGER NOT NULL
) STRICT;

-- Salda: the items and their observed values.
CREATE TABLE snapshot_items (
	id TEXT PRIMARY KEY NOT NULL,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	active_from TEXT NOT NULL,
	retired_from TEXT,
	account_id TEXT REFERENCES snapshot_items(id),
	position INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE TABLE snapshot_values (
	item_id TEXT NOT NULL REFERENCES snapshot_items(id),
	month TEXT NOT NULL,
	amount_grosz INTEGER NOT NULL,
	reused_from_month TEXT,
	PRIMARY KEY (item_id, month)
) STRICT;
CREATE TABLE confirmed_snapshot_suggestions (
	item_id TEXT NOT NULL,
	month TEXT NOT NULL,
	PRIMARY KEY (item_id, month),
	FOREIGN KEY (item_id, month) REFERENCES snapshot_values(item_id, month) ON DELETE CASCADE
) STRICT;

-- The accounts and term deposits backing each skarbonka, from a month on.
CREATE TABLE skarbonka_holdings (
	fund_id TEXT NOT NULL REFERENCES snapshot_items(id),
	effective_from TEXT NOT NULL,
	holdings TEXT NOT NULL CHECK (json_valid(holdings)),
	PRIMARY KEY (fund_id, effective_from)
) STRICT;
CREATE VIEW skarbonka_holding_periods AS
	WITH versions AS (
		SELECT fund_id, effective_from, holdings FROM skarbonka_holdings
		UNION ALL
		SELECT item.id, item.active_from, CASE WHEN item.account_id IS NULL THEN '[]' ELSE json_array(item.account_id) END
		FROM snapshot_items AS item WHERE item.kind = 'fund' AND NOT EXISTS (
			SELECT 1 FROM skarbonka_holdings WHERE fund_id = item.id AND effective_from = item.active_from
		)
	), periods AS (
		SELECT fund_id, effective_from, holdings,
			lead(effective_from, 1, '9999-13') OVER (PARTITION BY fund_id ORDER BY effective_from) AS next_month
		FROM versions
	)
	SELECT fund_id, effective_from, holdings, min(next_month, coalesce(item.retired_from, '9999-13')) AS until
	FROM periods JOIN snapshot_items AS item ON item.id = fund_id
	WHERE item.retired_from IS NULL OR effective_from < item.retired_from;

CREATE TABLE finished_months (
	month TEXT PRIMARY KEY NOT NULL
) STRICT;
CREATE TABLE reviewed_balances (
	item_id TEXT NOT NULL REFERENCES snapshot_items(id),
	month TEXT NOT NULL,
	difference_grosz INTEGER NOT NULL,
	PRIMARY KEY (month, item_id)
) STRICT;
CREATE TABLE reconciliation_notes (
	item_id TEXT NOT NULL REFERENCES snapshot_items(id),
	month TEXT NOT NULL,
	note TEXT NOT NULL,
	PRIMARY KEY (month, item_id)
) STRICT;

-- An FWN expense belongs to one year's plan. A recurring expense holds its annual
-- cost and a one-off expense its cost in that year. Position orders a year's
-- expenses; each section shows its own kind in that order.
CREATE TABLE fwn_expenses (
	year INTEGER NOT NULL,
	id TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('recurring', 'one-off')),
	name TEXT NOT NULL,
	amount_grosz INTEGER NOT NULL CHECK (amount_grosz >= 0),
	position INTEGER NOT NULL,
	PRIMARY KEY (year, id)
) STRICT;

-- FWD is one current list of planned purchases, not dated by month and not linked
-- to Budżet or Salda. An item is planned until it is bought; its purchase month
-- then holds the month it was bought. Position orders the planned items.
CREATE TABLE fwd_plan_items (
	id TEXT PRIMARY KEY NOT NULL,
	name TEXT NOT NULL,
	target_grosz INTEGER NOT NULL CHECK (target_grosz >= 0),
	start_month TEXT NOT NULL,
	purchase_month TEXT NOT NULL CHECK (start_month <= purchase_month),
	set_aside_grosz INTEGER NOT NULL CHECK (set_aside_grosz >= 0),
	note TEXT NOT NULL,
	position INTEGER NOT NULL,
	bought INTEGER NOT NULL DEFAULT 0 CHECK (bought IN (0, 1)),
	price_grosz INTEGER CHECK (price_grosz >= 0)
) STRICT;

-- Opłaty is one current list, not dated by month and not linked to Budżet or
-- Salda. An opłata has either charges in some calendar months or, when the months
-- are unknown, an annual cost. Position orders the list.
CREATE TABLE bills (
	id TEXT PRIMARY KEY NOT NULL,
	name TEXT NOT NULL,
	charges TEXT NOT NULL CHECK (json_valid(charges)),
	annual_cost_grosz INTEGER CHECK (annual_cost_grosz >= 0),
	linked_item_id TEXT,
	payment_method TEXT NOT NULL DEFAULT 'automatic' CHECK (payment_method IN ('automatic', 'manual')),
	position INTEGER NOT NULL
) STRICT;

CREATE TABLE save_receipts (
	id TEXT PRIMARY KEY,
	fingerprint BLOB NOT NULL
);
CREATE TABLE cutover_sign_offs (
	month TEXT PRIMARY KEY NOT NULL,
	revision TEXT NOT NULL,
	signed_at TEXT NOT NULL,
	formula_notes TEXT NOT NULL
) STRICT;

-- Budżet: entries, the rule each follows from a month on, and monthly amounts.
CREATE TABLE budget_entries (
	id TEXT PRIMARY KEY NOT NULL,
	name TEXT NOT NULL,
	active_from TEXT NOT NULL,
	direction TEXT NOT NULL DEFAULT 'expense' CHECK (direction IN ('income', 'expense')),
	position INTEGER NOT NULL DEFAULT 0
) STRICT;
-- A workbook may identify a fixed entry without its default, so that can be null.
CREATE TABLE budget_rules (
	entry_id TEXT NOT NULL REFERENCES budget_entries(id),
	effective_from TEXT NOT NULL,
	kind TEXT NOT NULL,
	default_amount_grosz INTEGER,
	payday TEXT CHECK (payday IS NULL OR (kind = 'fixed'
		AND payday IN ('monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday'))),
	PRIMARY KEY (entry_id, effective_from),
	CHECK (kind = 'fixed' OR (kind IN ('variable', 'remainder') AND default_amount_grosz IS NULL))
) STRICT;
CREATE TABLE budget_retirements (
	entry_id TEXT PRIMARY KEY NOT NULL REFERENCES budget_entries(id),
	month TEXT NOT NULL
) STRICT;
CREATE TABLE budget_amounts (
	entry_id TEXT NOT NULL REFERENCES budget_entries(id),
	month TEXT NOT NULL,
	planned_override_grosz INTEGER,
	recorded_amount_grosz INTEGER,
	reviewed_proposal_grosz INTEGER,
	PRIMARY KEY (entry_id, month)
) STRICT;

-- Imported Excel history: its budget entries and the evidence for every record.
CREATE TABLE history_budget_entries (
	entry_id TEXT PRIMARY KEY NOT NULL REFERENCES budget_entries(id)
) STRICT;
CREATE TABLE history_imports (
	month TEXT NOT NULL,
	section TEXT NOT NULL,
	record_id TEXT NOT NULL,
	evidence TEXT NOT NULL,
	PRIMARY KEY (month, section, record_id)
) STRICT;

-- Where an entry's contributions go from a month on, and where each recorded one went.
CREATE TABLE contribution_links (
	entry_id TEXT NOT NULL REFERENCES budget_entries(id),
	effective_from TEXT NOT NULL,
	destination_id TEXT REFERENCES snapshot_items(id),
	PRIMARY KEY (entry_id, effective_from)
) STRICT;
CREATE TABLE recorded_destinations (
	entry_id TEXT NOT NULL,
	month TEXT NOT NULL,
	destination_id TEXT REFERENCES snapshot_items(id),
	PRIMARY KEY (entry_id, month),
	FOREIGN KEY (entry_id, month) REFERENCES budget_amounts(entry_id, month)
) STRICT;
CREATE INDEX recorded_destinations_by_item ON recorded_destinations(destination_id, month);

-- Every recording path uses budget_amounts, including remainder review and copied
-- suggestions, so triggers keep recorded_destinations in step with it.
CREATE TRIGGER link_inserted_contribution
AFTER INSERT ON budget_amounts WHEN NEW.recorded_amount_grosz IS NOT NULL
BEGIN
	INSERT INTO recorded_destinations (entry_id, month, destination_id)
	VALUES (NEW.entry_id, NEW.month, (
		SELECT destination_id FROM contribution_links
		WHERE entry_id = NEW.entry_id AND effective_from <= NEW.month
			AND (entry_id NOT IN (SELECT entry_id FROM history_budget_entries) OR effective_from = NEW.month)
		ORDER BY effective_from DESC LIMIT 1
	));
END;
CREATE TRIGGER link_new_recording
AFTER UPDATE OF recorded_amount_grosz ON budget_amounts
WHEN OLD.recorded_amount_grosz IS NULL AND NEW.recorded_amount_grosz IS NOT NULL
BEGIN
	INSERT INTO recorded_destinations (entry_id, month, destination_id)
	VALUES (NEW.entry_id, NEW.month, (
		SELECT destination_id FROM contribution_links
		WHERE entry_id = NEW.entry_id AND effective_from <= NEW.month
			AND (entry_id NOT IN (SELECT entry_id FROM history_budget_entries) OR effective_from = NEW.month)
		ORDER BY effective_from DESC LIMIT 1
	));
END;
CREATE TRIGGER clear_recorded_destination
AFTER UPDATE OF recorded_amount_grosz ON budget_amounts WHEN NEW.recorded_amount_grosz IS NULL
BEGIN
	DELETE FROM recorded_destinations WHERE entry_id = NEW.entry_id AND month = NEW.month;
END;

-- The entry behind the single monthly amount, which every budget starts with.
INSERT INTO budget_entries (id, name, active_from, position) VALUES ('monthly-amount', 'Kwota miesięczna', '0001-01', 1);
INSERT INTO budget_rules (entry_id, effective_from, kind) VALUES ('monthly-amount', '0001-01', 'variable');
