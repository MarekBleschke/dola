-- Balances become sums of transactions (docs/adr/0003). The typed balances, the balance
-- changes and what compared them go, once the transactions that add up to them are there.
CREATE TABLE ledger_transactions (
	id TEXT PRIMARY KEY NOT NULL,
	item_id TEXT NOT NULL REFERENCES ledger_snapshot_items(id),
	day TEXT NOT NULL,
	amount_grosz INTEGER NOT NULL CHECK (amount_grosz <> 0 OR is_opening = 1),
	description TEXT NOT NULL,
	is_opening INTEGER NOT NULL CHECK (is_opening IN (0, 1)),
	position INTEGER NOT NULL
) STRICT;
CREATE TABLE ledger_former_notes (
	item_id TEXT NOT NULL REFERENCES ledger_snapshot_items(id),
	month TEXT NOT NULL,
	note TEXT NOT NULL,
	PRIMARY KEY (month, item_id)
) STRICT;

-- A contribution gets a day and a description. Mera now stores where it went itself, as
-- only it knows today's date, so the triggers go.
DROP TRIGGER ledger_link_inserted_contribution;
DROP TRIGGER ledger_link_new_recording;
DROP TRIGGER ledger_clear_recorded_destination;
CREATE TABLE new_recorded_destinations (
	entry_id TEXT NOT NULL,
	month TEXT NOT NULL,
	destination_id TEXT REFERENCES ledger_snapshot_items(id),
	day TEXT NOT NULL,
	description TEXT NOT NULL,
	PRIMARY KEY (entry_id, month),
	FOREIGN KEY (entry_id, month) REFERENCES ledger_budget_amounts(entry_id, month)
) STRICT;
INSERT INTO new_recorded_destinations (entry_id, month, destination_id, day, description)
SELECT entry_id, month, destination_id, date(month || '-01', '+1 month', '-1 day'), '' FROM ledger_recorded_destinations;
DROP TABLE ledger_recorded_destinations;
ALTER TABLE new_recorded_destinations RENAME TO ledger_recorded_destinations;
CREATE INDEX ledger_recorded_destinations_by_item ON ledger_recorded_destinations(destination_id, month);

-- What already moved a balance: the contributions and the balance changes.
CREATE TEMP TABLE moves AS
	SELECT destination_id AS item_id, month, recorded_amount_grosz AS amount_grosz
	FROM ledger_recorded_destinations JOIN ledger_budget_amounts USING (entry_id, month)
	WHERE destination_id IS NOT NULL
	UNION ALL
	SELECT item_id, month, amount_grosz FROM ledger_balance_changes;

INSERT INTO ledger_transactions (id, item_id, day, amount_grosz, description, is_opening, position)
SELECT id, item_id, date(month || '-01', '+1 month', '-1 day'), amount_grosz, description, 0, position
FROM ledger_balance_changes;

-- The first typed balance becomes the opening transaction, and a later one a transaction
-- of the difference it leaves. Both leave out what moved the balance since the one before.
WITH typed AS (
	SELECT item_id, month, amount_grosz,
		lag(month, 1, '') OVER (PARTITION BY item_id ORDER BY month) AS since,
		lag(amount_grosz, 1, 0) OVER (PARTITION BY item_id ORDER BY month) AS before_grosz
	FROM ledger_snapshot_values
), differences AS (
	SELECT item_id, month, since = '' AS is_opening,
		amount_grosz - before_grosz - coalesce((
			SELECT sum(moves.amount_grosz) FROM moves
			WHERE moves.item_id = typed.item_id AND moves.month > typed.since AND moves.month <= typed.month
		), 0) AS amount_grosz
	FROM typed
)
INSERT INTO ledger_transactions (id, item_id, day, amount_grosz, description, is_opening, position)
SELECT lower(hex(randomblob(16))), item_id,
	CASE WHEN is_opening THEN month || '-01' ELSE date(month || '-01', '+1 month', '-1 day') END,
	amount_grosz, coalesce(trim(note, char(9, 10, 13, 32)), ''), is_opening,
	(SELECT coalesce(max(position), 0) FROM ledger_balance_changes) + row_number() OVER (ORDER BY month, item_id)
FROM differences LEFT JOIN ledger_reconciliation_notes USING (item_id, month)
WHERE is_opening OR amount_grosz <> 0;

-- A note of a month that got neither of them has no transaction to describe.
INSERT INTO ledger_former_notes (item_id, month, note)
SELECT item_id, month, trim(note, char(9, 10, 13, 32)) FROM ledger_reconciliation_notes AS old
WHERE trim(note, char(9, 10, 13, 32)) <> '' AND NOT EXISTS (
	SELECT 1 FROM ledger_transactions AS made
	WHERE made.item_id = old.item_id AND substr(made.day, 1, 7) = old.month
		AND made.id NOT IN (SELECT id FROM ledger_balance_changes)
);

CREATE INDEX ledger_transactions_by_item ON ledger_transactions(item_id, day);
CREATE UNIQUE INDEX ledger_opening_transactions ON ledger_transactions(item_id) WHERE is_opening = 1;

-- Balances now carry forward, so a month doesn't show by itself that it has only Excel
-- totals. The table keeps the ones that do.
CREATE TEMP TABLE counted AS
	SELECT item.id AS item_id, item.kind, item.active_from, item.retired_from, months.month
	FROM ledger_snapshot_items AS item
	JOIN (SELECT month FROM ledger_excel_total_months UNION SELECT month FROM ledger_finished_months) AS months
		ON item.active_from <= months.month AND (item.retired_from IS NULL OR item.retired_from > months.month)
	WHERE NOT EXISTS (
		SELECT 1 FROM ledger_skarbonka_holding_periods AS period
		WHERE period.fund_id = item.id AND period.effective_from <= months.month AND months.month < period.until
			AND json_array_length(period.holdings) > 0
	);
DELETE FROM ledger_excel_total_months WHERE month IN (
	SELECT month FROM counted JOIN ledger_snapshot_values USING (item_id, month)
);

-- Every typed balance and the net worth of every finished month stay the same. A row here
-- that breaks its constraint stops the migration, which then changes nothing.
CREATE TEMP TABLE balances AS
	SELECT months.item_id, months.month, (
		SELECT sum(amount_grosz) FROM (
			SELECT amount_grosz FROM ledger_transactions WHERE item_id = months.item_id AND substr(day, 1, 7) <= months.month
			UNION ALL
			SELECT recorded_amount_grosz
			FROM ledger_recorded_destinations JOIN ledger_budget_amounts USING (entry_id, month)
			WHERE destination_id = months.item_id AND month <= months.month
		)
	) AS amount_grosz
	FROM (SELECT item_id, month FROM ledger_snapshot_values UNION SELECT item_id, month FROM counted) AS months
	JOIN ledger_transactions AS opening ON opening.item_id = months.item_id AND opening.is_opening = 1
		AND substr(opening.day, 1, 7) <= months.month;
CREATE TEMP TABLE conversion_check (
	changed_balances INTEGER NOT NULL CONSTRAINT every_typed_balance_stays_the_same CHECK (changed_balances = 0),
	changed_months INTEGER NOT NULL CONSTRAINT net_worth_of_finished_months_stays_the_same CHECK (changed_months = 0)
);
INSERT INTO conversion_check
SELECT (
	SELECT count(*) FROM ledger_snapshot_values AS typed LEFT JOIN balances USING (item_id, month)
	WHERE typed.amount_grosz IS NOT balances.amount_grosz
), (
	SELECT count(*) FROM ledger_finished_months AS finished
	WHERE month NOT IN (SELECT month FROM ledger_excel_total_months) AND (
		SELECT total(iif(kind = 'liability', -amount_grosz, amount_grosz))
		FROM counted JOIN ledger_snapshot_values USING (item_id, month) WHERE month = finished.month
	) <> (
		SELECT total(iif(kind = 'liability', -amount_grosz, amount_grosz))
		FROM counted JOIN balances USING (item_id, month) WHERE month = finished.month
	)
);

DROP TABLE conversion_check;
DROP TABLE balances;
DROP TABLE counted;
DROP TABLE moves;
DROP TABLE ledger_confirmed_snapshot_suggestions;
DROP TABLE ledger_snapshot_values;
DROP TABLE ledger_reviewed_balances;
DROP TABLE ledger_reconciliation_notes;
DROP TABLE ledger_balance_changes;
