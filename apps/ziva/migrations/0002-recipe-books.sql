-- Recipe books, collections of recipes put together by hand. There are none to
-- start with.
CREATE TABLE mealprep_recipe_books (
  id   INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (trim(name) <> '')
) STRICT;
