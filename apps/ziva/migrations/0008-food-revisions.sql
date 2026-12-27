-- Counts the saves of each food, so that a save based on an older one is refused.
ALTER TABLE mealprep_foods ADD COLUMN revision INTEGER NOT NULL DEFAULT 1;
