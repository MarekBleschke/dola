package database_test

import (
	"slices"
	"testing"
)

// TestRecipesKeepEverythingWhenTheirIDsStopBeingReused migrates a database on
// the schema before request keys. The migration makes the recipes table anew, so
// the recipe has something in every table that points at it.
func TestRecipesKeepEverythingWhenTheirIDsStopBeingReused(t *testing.T) {
	db := migrateLibrary(t, 6,
		`UPDATE mealprep_recipes SET override_calories = 500, override_protein = 40, override_carbs = 45, override_fat = 15, description = 'Bake.' WHERE id = 3`,
		`INSERT INTO mealprep_recipe_tags (recipe_id, tag) VALUES (3, 'dinner')`,
		`INSERT INTO mealprep_ingredients (recipe_id, position, amount, unit, name) VALUES (3, 0, 250, 'g', 'Lasagna sheets')`,
		`INSERT INTO mealprep_recipe_books (id, name) VALUES (1, 'Weekend')`,
		`INSERT INTO mealprep_recipe_book_recipes (book_id, recipe_id) VALUES (1, 3)`,
		`INSERT INTO mealprep_plans (id, name) VALUES (1, 'Week')`,
		`INSERT INTO mealprep_plan_days (id, plan_id, position, label) VALUES (1, 1, 0, 'Monday')`,
		`INSERT INTO mealprep_plan_meals (id, day_id, position, meal_type_id, recipe_id, servings) VALUES (1, 1, 0, 1, 3, 2)`,
	)

	kept := column(t, db, `
		SELECT concat_ws(':', r.id, r.revision, r.name, r.servings, r.override_calories, r.override_protein, r.override_carbs,
			r.override_fat, r.description, r.variant_group_id, t.tag, i.name, b.book_id, m.id)
		FROM mealprep_recipes r
		JOIN mealprep_recipe_tags t ON t.recipe_id = r.id
		JOIN mealprep_ingredients i ON i.recipe_id = r.id
		JOIN mealprep_recipe_book_recipes b ON b.recipe_id = r.id
		JOIN mealprep_plan_meals m ON m.recipe_id = r.id`)
	if want := []string{"3:5:High-protein lasagna:4.0:500.0:40.0:45.0:15.0:Bake.:7:dinner:Lasagna sheets:1:1"}; !slices.Equal(kept, want) {
		t.Errorf("recipes = %q, want %q", kept, want)
	}

	exec(t, db, `PRAGMA foreign_keys = ON`)
	exec(t, db, `DELETE FROM mealprep_plans`)
	exec(t, db, `DELETE FROM mealprep_recipes WHERE id = 3`)
	exec(t, db, `INSERT INTO mealprep_recipes (name, servings) VALUES ('Dal', 2)`)
	if got := column(t, db, `SELECT id FROM mealprep_recipes`); !slices.Equal(got, []string{"4"}) {
		t.Errorf("the next recipe's ID = %q, want 4", got)
	}
}
