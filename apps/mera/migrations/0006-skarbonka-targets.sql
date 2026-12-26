-- How much a skarbonka is meant to reach and by which month, and a note. They belong to the
-- whole skarbonka, not to a month. Items that are already there have none.
ALTER TABLE ledger_snapshot_items ADD COLUMN target_grosz INTEGER CHECK (target_grosz > 0);
ALTER TABLE ledger_snapshot_items ADD COLUMN target_month TEXT;
ALTER TABLE ledger_snapshot_items ADD COLUMN note TEXT NOT NULL DEFAULT '';
