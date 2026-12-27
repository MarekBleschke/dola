-- The whole schema of the one database, applied once to a fresh file. Every
-- change here needs a numbered script in migrations/ that carries an existing
-- database to the same result: see migrations/README.md.
--
-- Every table carries its module's prefix: SQLite has one namespace, and modules
-- share it. Shared tables use platform_.

-- The single row holds the number of the last migration applied. ziva writes
-- it; scripts leave it alone.
CREATE TABLE platform_schema (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  version INTEGER NOT NULL
) STRICT;

-- The changes made under a request key, so that a repeat changes nothing.
-- operation is the API's operation ID, fingerprint a hash of the content asked
-- for, and made a JSON list of the ids of what the change made. A key is saved
-- with its change and deleted 30 days later. created_at is in UTC, as
-- 2026-01-31T18:00:00Z.
CREATE TABLE platform_request_keys (
  key         TEXT PRIMARY KEY CHECK (key <> ''),
  operation   TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  made        TEXT NOT NULL CHECK (json_valid(made)),
  created_at  TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE INDEX platform_request_keys_created_at ON platform_request_keys (created_at);

-- NOCASE folds ASCII only, so the use case still compares names in full.
CREATE TABLE mealprep_meal_types (
  id       INTEGER PRIMARY KEY,
  name     TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (trim(name) <> ''),
  position INTEGER NOT NULL
) STRICT;

-- A variant group gathers recipes that are versions of the same dish. NOCASE
-- folds ASCII only, so the use case still compares names in full.
-- AUTOINCREMENT keeps a deleted group's id from naming the next group made.
CREATE TABLE mealprep_variant_groups (
  id   INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (trim(name) <> '')
) STRICT;

-- The override_ columns hold the macro override per serving: all four or none.
-- variant_group_id is the variant group the recipe belongs to, NULL for none.
-- AUTOINCREMENT keeps a deleted recipe's id from naming the next recipe made, so
-- that a request key never leads to another recipe.
CREATE TABLE mealprep_recipes (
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

CREATE INDEX mealprep_recipes_variant_group ON mealprep_recipes (variant_group_id);

CREATE TABLE mealprep_recipe_tags (
  recipe_id INTEGER NOT NULL REFERENCES mealprep_recipes (id) ON DELETE CASCADE,
  tag       TEXT NOT NULL CHECK (trim(tag) <> ''),
  PRIMARY KEY (recipe_id, tag)
) STRICT, WITHOUT ROWID;

-- A recipe book is a collection of recipes put together by hand. NOCASE folds
-- ASCII only, so the use case still compares names in full. AUTOINCREMENT keeps
-- a deleted book's address from opening the next book made.
CREATE TABLE mealprep_recipe_books (
  id   INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (trim(name) <> '')
) STRICT;

-- The recipes filed one by one in recipe books. A variant is filed as itself,
-- whatever its group.
CREATE TABLE mealprep_recipe_book_recipes (
  book_id   INTEGER NOT NULL REFERENCES mealprep_recipe_books (id) ON DELETE CASCADE,
  recipe_id INTEGER NOT NULL REFERENCES mealprep_recipes (id) ON DELETE CASCADE,
  PRIMARY KEY (book_id, recipe_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX mealprep_recipe_book_recipes_recipe ON mealprep_recipe_book_recipes (recipe_id);

-- The variant groups filed whole in recipe books. A book then holds whichever
-- recipes the group has at the time.
CREATE TABLE mealprep_recipe_book_variant_groups (
  book_id          INTEGER NOT NULL REFERENCES mealprep_recipe_books (id) ON DELETE CASCADE,
  variant_group_id INTEGER NOT NULL REFERENCES mealprep_variant_groups (id) ON DELETE CASCADE,
  PRIMARY KEY (book_id, variant_group_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX mealprep_recipe_book_variant_groups_group ON mealprep_recipe_book_variant_groups (variant_group_id);

-- A linked ingredient names its food. Deleting the food leaves the ingredient
-- by name, unlinked.
CREATE TABLE mealprep_ingredients (
  recipe_id INTEGER NOT NULL REFERENCES mealprep_recipes (id) ON DELETE CASCADE,
  position  INTEGER NOT NULL,
  amount    REAL NOT NULL CHECK (amount > 0),
  unit      TEXT,
  name      TEXT NOT NULL CHECK (trim(name) <> ''),
  food_id   INTEGER REFERENCES mealprep_foods (id) ON DELETE SET NULL,
  PRIMARY KEY (recipe_id, position)
) STRICT, WITHOUT ROWID;
CREATE INDEX mealprep_ingredients_food ON mealprep_ingredients (food_id);

-- A food's macros are per 100 g or per 100 ml, as its basis says. Its barcode is
-- a GTIN-14, held by at most one food. A food copied from the Catalog keeps the
-- product's key, so that the product is copied only once. AUTOINCREMENT keeps a deleted food's id
-- from naming the next food made. revision goes up with each save of the food.
CREATE TABLE mealprep_foods (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  name     TEXT NOT NULL CHECK (trim(name) <> ''),
  basis    TEXT NOT NULL CHECK (basis IN ('g', 'ml')),
  calories REAL NOT NULL CHECK (calories >= 0),
  protein  REAL NOT NULL CHECK (protein >= 0),
  carbs    REAL NOT NULL CHECK (carbs >= 0),
  fat      REAL NOT NULL CHECK (fat >= 0),
  barcode  TEXT CHECK (length(barcode) = 14 AND barcode NOT GLOB '*[^0-9]*'),
  catalog_key TEXT CHECK (trim(catalog_key) <> ''),
  revision INTEGER NOT NULL DEFAULT 1
) STRICT;
CREATE UNIQUE INDEX mealprep_foods_barcode ON mealprep_foods (barcode);
CREATE UNIQUE INDEX mealprep_foods_catalog_key ON mealprep_foods (catalog_key);

-- A portion's amount is in its food's basis unit. NOCASE folds ASCII only, so
-- the use case still compares portion names in full.
CREATE TABLE mealprep_food_portions (
  food_id  INTEGER NOT NULL REFERENCES mealprep_foods (id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  name     TEXT NOT NULL COLLATE NOCASE CHECK (trim(name) <> ''),
  amount   REAL NOT NULL CHECK (amount > 0),
  PRIMARY KEY (food_id, position),
  UNIQUE (food_id, name)
) STRICT, WITHOUT ROWID;

-- Remembered ingredient-name links: each food a name was linked to, under the
-- name's key (lowercased in full, which lower() can't do), and a sequence
-- number that grows with every link made. A name's most recent link is the one
-- auto-linking uses; a deleted food's links go with it.
CREATE TABLE mealprep_ingredient_links (
  name     TEXT NOT NULL CHECK (trim(name) <> ''),
  food_id  INTEGER NOT NULL REFERENCES mealprep_foods (id) ON DELETE CASCADE,
  sequence INTEGER NOT NULL,
  PRIMARY KEY (name, food_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX mealprep_ingredient_links_food ON mealprep_ingredient_links (food_id);

-- AUTOINCREMENT keeps a deleted plan's id from going to the next plan made, so
-- that its link, or a save from a tab still showing it, finds nothing.
CREATE TABLE mealprep_plans (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  revision   INTEGER NOT NULL DEFAULT 1,
  name       TEXT NOT NULL CHECK (trim(name) <> ''),
  is_current INTEGER NOT NULL DEFAULT 0 CHECK (is_current IN (0, 1)),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
) STRICT;

-- At most one plan is current; deleting it leaves none.
CREATE UNIQUE INDEX mealprep_plans_one_current ON mealprep_plans (is_current) WHERE is_current = 1;

-- A save updates the days and meals it keeps in place, so their ids go on naming
-- them. AUTOINCREMENT keeps a deleted day's or meal's id from naming the next one.
CREATE TABLE mealprep_plan_days (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  plan_id  INTEGER NOT NULL REFERENCES mealprep_plans (id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  label    TEXT NOT NULL,
  UNIQUE (plan_id, position)
) STRICT;

-- A meal has a recipe or a placeholder name, never both. Deleting a recipe in use
-- is restricted, so its meals must first become placeholders that keep its name.
-- position only keeps meals of the same type apart: meal type orders the day.
CREATE TABLE mealprep_plan_meals (
  id               INTEGER PRIMARY KEY AUTOINCREMENT,
  day_id           INTEGER NOT NULL REFERENCES mealprep_plan_days (id) ON DELETE CASCADE,
  position         INTEGER NOT NULL,
  meal_type_id     INTEGER NOT NULL REFERENCES mealprep_meal_types (id) ON DELETE RESTRICT,
  recipe_id        INTEGER REFERENCES mealprep_recipes (id) ON DELETE RESTRICT,
  placeholder_name TEXT CHECK (trim(placeholder_name) <> ''),
  servings         REAL NOT NULL CHECK (servings > 0),
  UNIQUE (day_id, position),
  CHECK ((recipe_id IS NULL) <> (placeholder_name IS NULL))
) STRICT;

CREATE INDEX mealprep_plan_meals_meal_type ON mealprep_plan_meals (meal_type_id);
CREATE INDEX mealprep_plan_meals_recipe ON mealprep_plan_meals (recipe_id);

CREATE TABLE mealprep_cook_order (
  plan_id   INTEGER NOT NULL REFERENCES mealprep_plans (id) ON DELETE CASCADE,
  recipe_id INTEGER NOT NULL REFERENCES mealprep_recipes (id) ON DELETE CASCADE,
  position  INTEGER NOT NULL,
  PRIMARY KEY (plan_id, recipe_id),
  UNIQUE (plan_id, position)
) STRICT;

CREATE INDEX mealprep_cook_order_recipe ON mealprep_cook_order (recipe_id);

CREATE TABLE mealprep_grocery_lists (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL CHECK (trim(name) <> ''),
  created_at TEXT NOT NULL,
  version    TEXT NOT NULL,
  -- The list key a device made when it created the list offline, which names
  -- the list wherever its id does. Lists created otherwise have none.
  key        TEXT
) STRICT;
CREATE UNIQUE INDEX mealprep_grocery_lists_key ON mealprep_grocery_lists (key);

CREATE TABLE mealprep_grocery_entries (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  list_id  INTEGER NOT NULL REFERENCES mealprep_grocery_lists (id) ON DELETE CASCADE,
  name     TEXT NOT NULL CHECK (trim(name) <> ''),
  amount   REAL CHECK (amount > 0),
  unit     TEXT,
  position INTEGER NOT NULL,
  checked  INTEGER NOT NULL DEFAULT 0 CHECK (checked IN (0, 1)),
  -- When the entry was last checked, as RFC 3339 UTC to the millisecond. Only a
  -- checked entry has one, and checks made before times were kept have none.
  checked_at TEXT CHECK (checked_at IS NULL OR checked = 1),
  -- The key of the add made on a device that brought the entry in, so changes
  -- from that device can name the item by it before they know its id.
  add_key TEXT
) STRICT;
CREATE INDEX mealprep_grocery_entries_list ON mealprep_grocery_entries (list_id);

CREATE TABLE mealprep_grocery_shares (
  entry_id    INTEGER NOT NULL REFERENCES mealprep_grocery_entries (id) ON DELETE CASCADE,
  position    INTEGER NOT NULL,
  recipe_name TEXT NOT NULL,
  plan_name   TEXT NOT NULL,
  amount      REAL NOT NULL CHECK (amount > 0),
  PRIMARY KEY (entry_id, position)
) STRICT, WITHOUT ROWID;

-- The keys of the adds already applied to a grocery list, so that a repeated add
-- changes nothing. They go with their list.
CREATE TABLE mealprep_grocery_applied_keys (
  list_id INTEGER NOT NULL REFERENCES mealprep_grocery_lists (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  PRIMARY KEY (list_id, key)
) STRICT, WITHOUT ROWID;

-- An intake entry is one thing eaten on a calendar date (YYYY-MM-DD), in one of
-- meal prep's meal types, which can't be deleted while entries use them. A
-- calorie entry holds what was typed: protein, carbs and fat are NULL when left
-- out, and calories are NULL only while unknown, as for a placeholder copied
-- from a plan. A food or recipe entry's name is the copied food or recipe name,
-- and the rest of its copy is in intake_food_entries or intake_recipe_entries.
-- plan_name is the name of the plan an entry was copied from, NULL for none.
-- AUTOINCREMENT keeps a removed entry's id from naming the next one.
CREATE TABLE intake_entries (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  date         TEXT NOT NULL CHECK (date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  meal_type_id INTEGER NOT NULL REFERENCES mealprep_meal_types (id) ON DELETE RESTRICT,
  kind         TEXT NOT NULL CHECK (kind IN ('calorie', 'food', 'recipe')),
  name         TEXT NOT NULL CHECK (trim(name) <> ''),
  calories     REAL CHECK (calories >= 0),
  protein      REAL CHECK (protein >= 0),
  carbs        REAL CHECK (carbs >= 0),
  fat          REAL CHECK (fat >= 0),
  plan_name    TEXT CHECK (trim(plan_name) <> ''),
  CHECK (kind = 'calorie' OR calories IS NULL),
  CHECK (kind = 'calorie' OR (protein IS NULL AND carbs IS NULL AND fat IS NULL))
) STRICT;
CREATE INDEX intake_entries_date ON intake_entries (date);
CREATE INDEX intake_entries_meal_type ON intake_entries (meal_type_id);

-- A food entry's copy of its food: the basis, macros per 100 of it, and the
-- portions, with the amount eaten in the basis unit or one of those portions.
-- food_id is a plain reference to the food it came from, never followed to
-- recompute, so it has no foreign key and outlives the food.
CREATE TABLE intake_food_entries (
  entry_id INTEGER PRIMARY KEY REFERENCES intake_entries (id) ON DELETE CASCADE,
  food_id  INTEGER,
  basis    TEXT NOT NULL CHECK (basis IN ('g', 'ml')),
  calories REAL NOT NULL CHECK (calories >= 0),
  protein  REAL NOT NULL CHECK (protein >= 0),
  carbs    REAL NOT NULL CHECK (carbs >= 0),
  fat      REAL NOT NULL CHECK (fat >= 0),
  amount   REAL NOT NULL CHECK (amount > 0),
  unit     TEXT NOT NULL CHECK (trim(unit) <> '')
) STRICT;

CREATE TABLE intake_food_entry_portions (
  entry_id INTEGER NOT NULL REFERENCES intake_food_entries (entry_id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  name     TEXT NOT NULL CHECK (trim(name) <> ''),
  amount   REAL NOT NULL CHECK (amount > 0),
  PRIMARY KEY (entry_id, position)
) STRICT, WITHOUT ROWID;

-- A recipe entry's copy of its recipe's macros per serving, all four or none
-- when they were unknown, and the servings eaten. recipe_id is a plain
-- reference to the recipe it came from, never followed to recompute, so it has
-- no foreign key and outlives the recipe.
CREATE TABLE intake_recipe_entries (
  entry_id INTEGER PRIMARY KEY REFERENCES intake_entries (id) ON DELETE CASCADE,
  recipe_id INTEGER,
  calories REAL CHECK (calories >= 0),
  protein  REAL CHECK (protein >= 0),
  carbs    REAL CHECK (carbs >= 0),
  fat      REAL CHECK (fat >= 0),
  servings REAL NOT NULL CHECK (servings > 0),
  CHECK ((calories IS NULL) = (protein IS NULL)
     AND (calories IS NULL) = (carbs IS NULL)
     AND (calories IS NULL) = (fat IS NULL))
) STRICT;

-- The regular Daily goal is kept as dated versions. A day uses the version with the
-- latest start_date on or before its date. Setting the goal on a date that
-- already has a version replaces it. A version that is the same every day is one
-- row of weekday 0. One by weekday is seven, 1 (Monday) to 7 (Sunday).
CREATE TABLE intake_daily_goals (
  start_date TEXT NOT NULL CHECK (start_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  weekday    INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 7),
  calories   REAL NOT NULL CHECK (calories >= 0),
  protein    REAL NOT NULL CHECK (protein >= 0),
  carbs      REAL NOT NULL CHECK (carbs >= 0),
  fat        REAL NOT NULL CHECK (fat >= 0),
  PRIMARY KEY (start_date, weekday)
) STRICT, WITHOUT ROWID;

-- The one-day goals: a date here uses its own goal instead of the regular one.
CREATE TABLE intake_one_day_goals (
  date     TEXT PRIMARY KEY CHECK (date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  calories REAL NOT NULL CHECK (calories >= 0),
  protein  REAL NOT NULL CHECK (protein >= 0),
  carbs    REAL NOT NULL CHECK (carbs >= 0),
  fat      REAL NOT NULL CHECK (fat >= 0)
) STRICT, WITHOUT ROWID;

CREATE TABLE intake_goal_tolerances (
  id               INTEGER PRIMARY KEY CHECK (id = 1),
  calories_percent REAL NOT NULL CHECK (calories_percent >= 0),
  protein_grams    REAL NOT NULL CHECK (protein_grams >= 0),
  fat_grams        REAL NOT NULL CHECK (fat_grams >= 0)
) STRICT;

INSERT INTO mealprep_meal_types (name, position) VALUES
  ('Breakfast', 1),
  ('Lunch', 2),
  ('Dinner', 3),
  ('Snack', 4);
