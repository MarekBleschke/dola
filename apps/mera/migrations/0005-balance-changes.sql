-- What was withdrawn from a skarbonka in a month, as a negative amount, or added to it
-- from outside Budżet. Position keeps the order in which changes were added.
CREATE TABLE ledger_balance_changes (
	id TEXT PRIMARY KEY NOT NULL,
	item_id TEXT NOT NULL REFERENCES ledger_snapshot_items(id),
	month TEXT NOT NULL,
	amount_grosz INTEGER NOT NULL CHECK (amount_grosz <> 0),
	description TEXT NOT NULL,
	position INTEGER NOT NULL
) STRICT;
