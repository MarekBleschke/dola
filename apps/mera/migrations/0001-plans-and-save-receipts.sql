-- The plans' tables start with their module's name, and the save receipts, which every
-- module uses, with platform_. Nothing refers to these tables: no view, trigger,
-- index or foreign key.
ALTER TABLE fwn_expenses RENAME TO plans_fwn_expenses;
ALTER TABLE fwd_plan_items RENAME TO plans_fwd_plan_items;
ALTER TABLE bills RENAME TO plans_bills;
ALTER TABLE save_receipts RENAME TO platform_save_receipts;
