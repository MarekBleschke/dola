-- How far from the Daily goal still counts as hitting it. No row until it is
-- changed from the defaults.
CREATE TABLE intake_goal_tolerances (
  id               INTEGER PRIMARY KEY CHECK (id = 1),
  calories_percent REAL NOT NULL CHECK (calories_percent >= 0),
  protein_grams    REAL NOT NULL CHECK (protein_grams >= 0),
  fat_grams        REAL NOT NULL CHECK (fat_grams >= 0)
) STRICT;
