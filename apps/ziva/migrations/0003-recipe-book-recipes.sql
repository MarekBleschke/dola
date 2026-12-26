-- The recipes filed one by one in recipe books. None are filed to start with.
CREATE TABLE mealprep_recipe_book_recipes (
  book_id   INTEGER NOT NULL REFERENCES mealprep_recipe_books (id) ON DELETE CASCADE,
  recipe_id INTEGER NOT NULL REFERENCES mealprep_recipes (id) ON DELETE CASCADE,
  PRIMARY KEY (book_id, recipe_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX mealprep_recipe_book_recipes_recipe ON mealprep_recipe_book_recipes (recipe_id);
