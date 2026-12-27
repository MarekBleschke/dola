package database_test

import (
	"slices"
	"testing"
)

// TestFoodsStartAtRevision1AndKeepEverythingThatPointsAtThem migrates a database
// on the schema before food revisions. The food has something in every table that
// points at it, and an intake entry that remembers its ID.
func TestFoodsStartAtRevision1AndKeepEverythingThatPointsAtThem(t *testing.T) {
	db := migrateLibrary(t, 7,
		`INSERT INTO mealprep_foods (id, name, basis, calories, protein, carbs, fat, barcode, catalog_key)
			VALUES (4, 'Lasagna sheets', 'g', 350, 12, 70, 2, '05900000000001', 'off:5900000000001'), (9, 'Milk', 'ml', 46, 3, 5, 1, NULL, NULL)`,
		`DELETE FROM mealprep_foods WHERE id = 9`,
		`INSERT INTO mealprep_food_portions (food_id, position, name, amount) VALUES (4, 0, 'sheet', 20)`,
		`INSERT INTO mealprep_ingredients (recipe_id, position, amount, unit, name, food_id) VALUES (3, 0, 250, 'g', 'Pasta', 4)`,
		`INSERT INTO mealprep_ingredient_links (name, food_id, sequence) VALUES ('pasta', 4, 1)`,
		`INSERT INTO intake_entries (id, date, meal_type_id, kind, name) VALUES (1, '2026-03-01', 1, 'food', 'Lasagna sheets')`,
		`INSERT INTO intake_food_entries (entry_id, food_id, amount, unit, basis, calories, protein, carbs, fat) VALUES (1, 4, 20, 'g', 'g', 350, 12, 70, 2)`,
	)

	kept := column(t, db, `
		SELECT concat_ws(':', f.id, f.revision, f.name, f.basis, f.calories, f.protein, f.carbs, f.fat, f.barcode, f.catalog_key,
			p.name, i.name, l.name, e.entry_id)
		FROM mealprep_foods f
		JOIN mealprep_food_portions p ON p.food_id = f.id
		JOIN mealprep_ingredients i ON i.food_id = f.id
		JOIN mealprep_ingredient_links l ON l.food_id = f.id
		JOIN intake_food_entries e ON e.food_id = f.id`)
	if want := []string{"4:1:Lasagna sheets:g:350.0:12.0:70.0:2.0:05900000000001:off:5900000000001:sheet:Pasta:pasta:1"}; !slices.Equal(kept, want) {
		t.Errorf("foods = %q, want %q", kept, want)
	}

	// A deleted food's ID still isn't used again.
	exec(t, db, `INSERT INTO mealprep_foods (name, basis, calories, protein, carbs, fat) VALUES ('Rice', 'g', 350, 7, 78, 1)`)
	if got := column(t, db, `SELECT id FROM mealprep_foods WHERE name = 'Rice'`); !slices.Equal(got, []string{"10"}) {
		t.Errorf("the next food's ID = %q, want 10", got)
	}
}
