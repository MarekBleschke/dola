-- A month with only Excel totals keeps its row, with the transactions that it had already.
-- So it shows only its totals again once whatever was recorded in it since is gone.
ALTER TABLE ledger_excel_total_months ADD COLUMN transaction_ids TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(transaction_ids));
UPDATE ledger_excel_total_months SET transaction_ids = (
	SELECT json_group_array(id ORDER BY position) FROM ledger_transactions WHERE substr(day, 1, 7) = ledger_excel_total_months.month
);
