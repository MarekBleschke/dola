-- An opłata always has the months it is paid in. Mera can't know those of one that has only an
-- annual cost, so it refuses the database until the owner has chosen them.
CREATE TEMP TRIGGER refuse_annual_bills BEFORE UPDATE ON plans_bills
WHEN EXISTS (SELECT 1 FROM plans_bills WHERE annual_cost_grosz IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'choose the payment months of these opłaty in the previous version of Mera, then update again: '
		|| (SELECT group_concat(name, ', ') FROM plans_bills WHERE annual_cost_grosz IS NOT NULL));
END;
UPDATE plans_bills SET position = position;
DROP TRIGGER refuse_annual_bills;
ALTER TABLE plans_bills DROP COLUMN annual_cost_grosz;

-- The opłaty entry of Budżet, last in order. No finished month gets it.
INSERT INTO ledger_budget_entries (id, name, active_from, position)
SELECT 'monthly-bills', 'Opłaty miesięczne',
	max('2026-12', coalesce((SELECT strftime('%Y-%m', max(month) || '-01', '+1 month') FROM ledger_finished_months), '')),
	(SELECT coalesce(max(position), 0) + 1 FROM ledger_budget_entries);
INSERT INTO ledger_budget_rules (entry_id, effective_from, kind)
SELECT id, active_from, 'fixed' FROM ledger_budget_entries WHERE id = 'monthly-bills';
