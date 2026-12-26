-- The variant groups filed whole in recipe books. None are filed to start with.
CREATE TABLE mealprep_recipe_book_variant_groups (
  book_id          INTEGER NOT NULL REFERENCES mealprep_recipe_books (id) ON DELETE CASCADE,
  variant_group_id INTEGER NOT NULL REFERENCES mealprep_variant_groups (id) ON DELETE CASCADE,
  PRIMARY KEY (book_id, variant_group_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX mealprep_recipe_book_variant_groups_group ON mealprep_recipe_book_variant_groups (variant_group_id);
