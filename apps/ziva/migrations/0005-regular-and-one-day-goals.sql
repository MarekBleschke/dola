-- Goals by weekday. Every goal set so far is the same every day.
CREATE TABLE intake_daily_goals_new (
  start_date TEXT NOT NULL CHECK (start_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  weekday    INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 7),
  calories   REAL NOT NULL CHECK (calories >= 0),
  protein    REAL NOT NULL CHECK (protein >= 0),
  carbs      REAL NOT NULL CHECK (carbs >= 0),
  fat        REAL NOT NULL CHECK (fat >= 0),
  PRIMARY KEY (start_date, weekday)
) STRICT, WITHOUT ROWID;

INSERT INTO intake_daily_goals_new (start_date, weekday, calories, protein, carbs, fat)
SELECT start_date, 0, calories, protein, carbs, fat FROM intake_daily_goals;

DROP TABLE intake_daily_goals;
ALTER TABLE intake_daily_goals_new RENAME TO intake_daily_goals;

-- Goals of single dates. None are set to start with.
CREATE TABLE intake_one_day_goals (
  date     TEXT PRIMARY KEY CHECK (date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  calories REAL NOT NULL CHECK (calories >= 0),
  protein  REAL NOT NULL CHECK (protein >= 0),
  carbs    REAL NOT NULL CHECK (carbs >= 0),
  fat      REAL NOT NULL CHECK (fat >= 0)
) STRICT, WITHOUT ROWID;
