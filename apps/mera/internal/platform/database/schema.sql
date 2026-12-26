-- Mera's whole current schema, with the rows a fresh database starts with. A new
-- database is created from it. Change it together with a migration: see
-- migrations/README.md.

-- The schema version: the number of the last migration applied. Mera stamps it.
CREATE TABLE platform_schema (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	version INTEGER NOT NULL
) STRICT;

-- Salda: the items. Only a skarbonka has a target amount, a
-- target month or a note, which belong to it in every month.
CREATE TABLE ledger_snapshot_items (
	id TEXT PRIMARY KEY NOT NULL,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	active_from TEXT NOT NULL,
	retired_from TEXT,
	account_id TEXT REFERENCES ledger_snapshot_items(id),
	position INTEGER NOT NULL DEFAULT 0,
	target_grosz INTEGER CHECK (target_grosz > 0),
	target_month TEXT,
	note TEXT NOT NULL DEFAULT ''
) STRICT;

-- What raised or lowered an item's balance, which is the sum of its transactions. The
-- first one is its opening transaction, and the only one here that can be zero. The
-- contributions from Budżet are transactions too, which can also be zero, but they are kept
-- in ledger_recorded_destinations. Position keeps the order in which the ones here were added. Two that are one change, such as a transfer,
-- name each other as their pair, which is checked once both are stored or deleted.
CREATE TABLE ledger_transactions (
	id TEXT PRIMARY KEY NOT NULL,
	item_id TEXT NOT NULL REFERENCES ledger_snapshot_items(id),
	day TEXT NOT NULL,
	amount_grosz INTEGER NOT NULL CHECK (amount_grosz <> 0 OR is_opening = 1),
	description TEXT NOT NULL,
	is_opening INTEGER NOT NULL CHECK (is_opening IN (0, 1)),
	position INTEGER NOT NULL,
	pair_id TEXT REFERENCES ledger_transactions(id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE INDEX ledger_transactions_by_item ON ledger_transactions(item_id, day);
CREATE UNIQUE INDEX ledger_opening_transactions ON ledger_transactions(item_id) WHERE is_opening = 1;
CREATE UNIQUE INDEX ledger_transaction_pairs ON ledger_transactions(pair_id);
-- Notes about a month's typed balance, from before balances were sums of transactions,
-- that no transaction could take over. They are only read.
CREATE TABLE ledger_former_notes (
	item_id TEXT NOT NULL REFERENCES ledger_snapshot_items(id),
	month TEXT NOT NULL,
	note TEXT NOT NULL,
	PRIMARY KEY (month, item_id)
) STRICT;

-- The balance that the owner last set for an item in a month. It counts as checked only
-- while the item still has that balance, so nothing that changes one has to clear it here.
CREATE TABLE ledger_checked_balances (
	item_id TEXT NOT NULL REFERENCES ledger_snapshot_items(id),
	month TEXT NOT NULL,
	amount_grosz INTEGER NOT NULL,
	PRIMARY KEY (month, item_id)
) STRICT;

-- The accounts and term deposits backing each skarbonka, from a month on.
CREATE TABLE ledger_skarbonka_holdings (
	fund_id TEXT NOT NULL REFERENCES ledger_snapshot_items(id),
	effective_from TEXT NOT NULL,
	holdings TEXT NOT NULL CHECK (json_valid(holdings)),
	PRIMARY KEY (fund_id, effective_from)
) STRICT;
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

CREATE TABLE ledger_finished_months (
	month TEXT PRIMARY KEY NOT NULL
) STRICT;

-- An FWN expense belongs to one year's plan. A recurring expense holds its annual
-- cost and a one-off expense its cost in that year. Position orders a year's
-- expenses; each section shows its own kind in that order.
CREATE TABLE plans_fwn_expenses (
	year INTEGER NOT NULL,
	id TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('recurring', 'one-off')),
	name TEXT NOT NULL,
	amount_grosz INTEGER NOT NULL CHECK (amount_grosz >= 0),
	position INTEGER NOT NULL,
	PRIMARY KEY (year, id)
) STRICT;

-- Opłaty is one current list, not dated by month. A monthly opłata has charges in some
-- calendar months, and maybe the day of the month it is paid. A weekly one has no charges, but
-- its weekday, weekly amount and months. The payment day and the item of Salda it is paid from
-- are for information only. Position orders the list.
CREATE TABLE plans_bills (
	id TEXT PRIMARY KEY NOT NULL,
	name TEXT NOT NULL,
	charges TEXT NOT NULL CHECK (json_valid(charges)),
	linked_item_id TEXT,
	payment_method TEXT NOT NULL DEFAULT 'automatic' CHECK (payment_method IN ('automatic', 'manual')),
	position INTEGER NOT NULL,
	payment_day INTEGER CHECK (payment_day BETWEEN 1 AND 31),
	weekly TEXT CHECK (weekly IS NULL OR (json_valid(weekly) AND json_array_length(charges) = 0 AND payment_day IS NULL))
) STRICT;

-- Which saves were stored, so that a client can repeat one safely. The fingerprint
-- tells the change it belongs to.
CREATE TABLE platform_save_receipts (
	id TEXT PRIMARY KEY,
	fingerprint BLOB NOT NULL
);

-- Budżet: entries, the rule each follows from a month on, and monthly amounts.
CREATE TABLE ledger_budget_entries (
	id TEXT PRIMARY KEY NOT NULL,
	name TEXT NOT NULL,
	active_from TEXT NOT NULL,
	direction TEXT NOT NULL DEFAULT 'expense' CHECK (direction IN ('income', 'expense')),
	position INTEGER NOT NULL DEFAULT 0
) STRICT;
-- A workbook may identify a fixed entry without its default, so that can be null.
CREATE TABLE ledger_budget_rules (
	entry_id TEXT NOT NULL REFERENCES ledger_budget_entries(id),
	effective_from TEXT NOT NULL,
	kind TEXT NOT NULL,
	default_amount_grosz INTEGER,
	payday TEXT CHECK (payday IS NULL OR (kind = 'fixed'
		AND payday IN ('monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday'))),
	PRIMARY KEY (entry_id, effective_from),
	CHECK (kind = 'fixed' OR (kind = 'variable' AND default_amount_grosz IS NULL))
) STRICT;
CREATE TABLE ledger_budget_retirements (
	entry_id TEXT PRIMARY KEY NOT NULL REFERENCES ledger_budget_entries(id),
	month TEXT NOT NULL
) STRICT;
CREATE TABLE ledger_budget_amounts (
	entry_id TEXT NOT NULL REFERENCES ledger_budget_entries(id),
	month TEXT NOT NULL,
	planned_override_grosz INTEGER,
	recorded_amount_grosz INTEGER,
	PRIMARY KEY (entry_id, month)
) STRICT;

-- The entries that came from the Excel history. They count only in the months they have
-- a rule in.
CREATE TABLE ledger_imported_entries (
	entry_id TEXT PRIMARY KEY NOT NULL REFERENCES ledger_budget_entries(id)
) STRICT;
-- The months that the Excel history has only totals of Salda for, each with the transactions
-- that the conversion of typed balances left in it. While a month has any other transaction,
-- or a balance that the owner set, it shows the balances of its items instead.
CREATE TABLE ledger_excel_total_months (
	month TEXT PRIMARY KEY NOT NULL,
	transaction_ids TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(transaction_ids))
) STRICT;

-- Where an entry's contributions go from a month on, and where each recorded one went. A
-- recorded amount that went to an item is a transaction of it, with this day and
-- description. Every recorded amount has a row here.
CREATE TABLE ledger_contribution_links (
	entry_id TEXT NOT NULL REFERENCES ledger_budget_entries(id),
	effective_from TEXT NOT NULL,
	destination_id TEXT REFERENCES ledger_snapshot_items(id),
	PRIMARY KEY (entry_id, effective_from)
) STRICT;
CREATE TABLE ledger_recorded_destinations (
	entry_id TEXT NOT NULL,
	month TEXT NOT NULL,
	destination_id TEXT REFERENCES ledger_snapshot_items(id),
	day TEXT NOT NULL,
	description TEXT NOT NULL,
	PRIMARY KEY (entry_id, month),
	FOREIGN KEY (entry_id, month) REFERENCES ledger_budget_amounts(entry_id, month)
) STRICT;
CREATE INDEX ledger_recorded_destinations_by_item ON ledger_recorded_destinations(destination_id, month);

-- The entry behind the single monthly amount, which every budget starts with.
INSERT INTO ledger_budget_entries (id, name, active_from, position) VALUES ('monthly-amount', 'Kwota miesięczna', '0001-01', 1);
INSERT INTO ledger_budget_rules (entry_id, effective_from, kind) VALUES ('monthly-amount', '0001-01', 'variable');

-- The opłaty entry, planned from plans_bills. It has no default of its own. A finished month
-- keeps the plan it was finished with as the planned override.
INSERT INTO ledger_budget_entries (id, name, active_from, position) VALUES ('monthly-bills', 'Opłaty miesięczne', '2026-12', 2);
INSERT INTO ledger_budget_rules (entry_id, effective_from, kind) VALUES ('monthly-bills', '2026-12', 'fixed');
