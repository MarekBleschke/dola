-- Variant groups, and the group each recipe may belong to. Every recipe starts
-- in none.
CREATE TABLE mealprep_variant_groups (
  id   INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (trim(name) <> '')
) STRICT;

ALTER TABLE mealprep_recipes
  ADD COLUMN variant_group_id INTEGER REFERENCES mealprep_variant_groups (id) ON DELETE SET NULL;

CREATE INDEX mealprep_recipes_variant_group ON mealprep_recipes (variant_group_id);
