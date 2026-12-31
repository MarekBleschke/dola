-- No plan is current any more: every plan is named explicitly. The mark is
-- discarded. The index names the column, so it goes first.
DROP INDEX mealprep_plans_one_current;
ALTER TABLE mealprep_plans DROP COLUMN is_current;
