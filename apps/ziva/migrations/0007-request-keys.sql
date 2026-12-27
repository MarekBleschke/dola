-- The changes made under a request key. There are none to start with.
CREATE TABLE platform_request_keys (
  key         TEXT PRIMARY KEY CHECK (key <> ''),
  operation   TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  made        TEXT NOT NULL CHECK (json_valid(made)),
  created_at  TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE INDEX platform_request_keys_created_at ON platform_request_keys (created_at);

-- Recipes get AUTOINCREMENT, so that a deleted recipe's id is never used again
-- and a request key can't lead to another recipe. That takes a new table; the
-- tables that point at it do so by its name, which stays.
CREATE TABLE mealprep_recipes_new (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  revision          INTEGER NOT NULL DEFAULT 1,
  name              TEXT NOT NULL CHECK (trim(name) <> ''),
  servings          REAL NOT NULL CHECK (servings > 0),
  override_calories REAL,
  override_protein  REAL,
  override_carbs    REAL,
  override_fat      REAL,
  description       TEXT NOT NULL DEFAULT '',
  variant_group_id  INTEGER REFERENCES mealprep_variant_groups (id) ON DELETE SET NULL,
  CHECK ((override_calories IS NULL) = (override_protein IS NULL)
     AND (override_calories IS NULL) = (override_carbs IS NULL)
     AND (override_calories IS NULL) = (override_fat IS NULL))
) STRICT;

INSERT INTO mealprep_recipes_new (id, revision, name, servings,
  override_calories, override_protein, override_carbs, override_fat, description, variant_group_id)
SELECT id, revision, name, servings,
  override_calories, override_protein, override_carbs, override_fat, description, variant_group_id
FROM mealprep_recipes;

DROP TABLE mealprep_recipes;
ALTER TABLE mealprep_recipes_new RENAME TO mealprep_recipes;

CREATE INDEX mealprep_recipes_variant_group ON mealprep_recipes (variant_group_id);
