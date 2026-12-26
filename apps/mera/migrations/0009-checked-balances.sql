-- The balances that the owner checks by setting their amount. None was until now.
CREATE TABLE ledger_checked_balances (
	item_id TEXT NOT NULL REFERENCES ledger_snapshot_items(id),
	month TEXT NOT NULL,
	amount_grosz INTEGER NOT NULL,
	PRIMARY KEY (month, item_id)
) STRICT;
