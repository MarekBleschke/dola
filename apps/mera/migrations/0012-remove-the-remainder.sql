-- No entry receives what the others leave any more. One that did is a variable entry, with
-- the amounts it recorded. Its planned amount was never stored, except for an imported
-- entry, which keeps it.
CREATE TABLE new_budget_rules (
	entry_id TEXT NOT NULL REFERENCES ledger_budget_entries(id),
	effective_from TEXT NOT NULL,
	kind TEXT NOT NULL,
	default_amount_grosz INTEGER,
	payday TEXT CHECK (payday IS NULL OR (kind = 'fixed'
		AND payday IN ('monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday'))),
	PRIMARY KEY (entry_id, effective_from),
	CHECK (kind = 'fixed' OR (kind = 'variable' AND default_amount_grosz IS NULL))
) STRICT;
INSERT INTO new_budget_rules (entry_id, effective_from, kind, default_amount_grosz, payday)
SELECT entry_id, effective_from, CASE kind WHEN 'remainder' THEN 'variable' ELSE kind END, default_amount_grosz, payday
FROM ledger_budget_rules ORDER BY rowid;
DROP TABLE ledger_budget_rules;
ALTER TABLE new_budget_rules RENAME TO ledger_budget_rules;

ALTER TABLE ledger_budget_amounts DROP COLUMN reviewed_proposal_grosz;
