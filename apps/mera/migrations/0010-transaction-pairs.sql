-- A transfer is two transactions, each of which names the other. The references are checked
-- when the change is committed, so that both can be stored or deleted, but never one.
ALTER TABLE ledger_transactions ADD COLUMN pair_id TEXT REFERENCES ledger_transactions(id) DEFERRABLE INITIALLY DEFERRED;
CREATE UNIQUE INDEX ledger_transaction_pairs ON ledger_transactions(pair_id);
