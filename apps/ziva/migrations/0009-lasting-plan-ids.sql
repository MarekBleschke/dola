-- Plan days and meals get AUTOINCREMENT, so that a deleted one's id is never used
-- again. That takes new tables; what points at the days does so by the table's
-- name, which stays. Plans have had it from the start.
CREATE TABLE mealprep_plan_days_new (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  plan_id  INTEGER NOT NULL REFERENCES mealprep_plans (id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  label    TEXT NOT NULL,
  UNIQUE (plan_id, position)
) STRICT;

INSERT INTO mealprep_plan_days_new (id, plan_id, position, label)
SELECT id, plan_id, position, label FROM mealprep_plan_days;

DROP TABLE mealprep_plan_days;
ALTER TABLE mealprep_plan_days_new RENAME TO mealprep_plan_days;

CREATE TABLE mealprep_plan_meals_new (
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

INSERT INTO mealprep_plan_meals_new (id, day_id, position, meal_type_id, recipe_id, placeholder_name, servings)
SELECT id, day_id, position, meal_type_id, recipe_id, placeholder_name, servings FROM mealprep_plan_meals;

DROP TABLE mealprep_plan_meals;
ALTER TABLE mealprep_plan_meals_new RENAME TO mealprep_plan_meals;

CREATE INDEX mealprep_plan_meals_meal_type ON mealprep_plan_meals (meal_type_id);
CREATE INDEX mealprep_plan_meals_recipe ON mealprep_plan_meals (recipe_id);
