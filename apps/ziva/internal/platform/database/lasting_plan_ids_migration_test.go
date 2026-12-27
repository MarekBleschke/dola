package database_test

import (
	"slices"
	"testing"
)

// TestPlansKeepTheirDaysMealsAndOrderWhenIDsStopBeingReused migrates a database on
// the schema before lasting plan IDs. The migration makes the tables of days and
// meals anew. Their rows are stored out of order, so that only their positions
// give the order.
func TestPlansKeepTheirDaysMealsAndOrderWhenIDsStopBeingReused(t *testing.T) {
	db := migrateLibrary(t, 8,
		`INSERT INTO mealprep_plans (id, revision, name, is_current, updated_at) VALUES
			(2, 4, 'Week', 1, '2026-03-01T10:00:00.000Z'), (5, 1, 'Spare', 0, '2026-03-02T10:00:00.000Z')`,
		`INSERT INTO mealprep_plan_days (id, plan_id, position, label) VALUES
			(3, 2, 1, 'Tuesday'), (8, 2, 0, 'Monday'), (9, 5, 0, 'Monday')`,
		`INSERT INTO mealprep_plan_meals (id, day_id, position, meal_type_id, recipe_id, placeholder_name, servings) VALUES
			(4, 8, 1, 3, NULL, 'Toast', 1), (6, 8, 0, 2, 3, NULL, 1.5), (7, 3, 0, 2, 3, NULL, 2), (12, 9, 0, 1, NULL, 'Eggs', 1)`,
		`INSERT INTO mealprep_cook_order (plan_id, recipe_id, position) VALUES (2, 3, 0)`,
	)

	plans := column(t, db, `
		SELECT concat_ws(':', p.id, p.revision, p.name, p.is_current, p.updated_at, c.recipe_id)
		FROM mealprep_plans p LEFT JOIN mealprep_cook_order c ON c.plan_id = p.id ORDER BY p.id`)
	if want := []string{"2:4:Week:1:2026-03-01T10:00:00.000Z:3", "5:1:Spare:0:2026-03-02T10:00:00.000Z"}; !slices.Equal(plans, want) {
		t.Errorf("plans = %q, want %q", plans, want)
	}
	meals := column(t, db, `
		SELECT concat_ws(':', d.plan_id, d.id, d.label, m.id, m.meal_type_id, coalesce(m.recipe_id, m.placeholder_name), m.servings)
		FROM mealprep_plan_days d JOIN mealprep_plan_meals m ON m.day_id = d.id
		ORDER BY d.plan_id, d.position, m.position`)
	if want := []string{"2:8:Monday:6:2:3:1.5", "2:8:Monday:4:3:Toast:1.0", "2:3:Tuesday:7:2:3:2.0", "5:9:Monday:12:1:Eggs:1.0"}; !slices.Equal(meals, want) {
		t.Errorf("meals = %q, want %q", meals, want)
	}

	// Deleting the plan with the highest IDs takes its rows along, and none of
	// their IDs come back.
	exec(t, db, `PRAGMA foreign_keys = ON`)
	exec(t, db, `DELETE FROM mealprep_plans WHERE id = 5`)
	exec(t, db, `INSERT INTO mealprep_plans (name) VALUES ('Next')`)
	exec(t, db, `INSERT INTO mealprep_plan_days (plan_id, position, label) VALUES (6, 0, 'Friday')`)
	exec(t, db, `INSERT INTO mealprep_plan_meals (day_id, position, meal_type_id, placeholder_name, servings) VALUES (10, 0, 1, 'Soup', 1)`)
	next := column(t, db, `SELECT concat_ws(':', d.plan_id, d.id, m.id) FROM mealprep_plan_days d JOIN mealprep_plan_meals m ON m.day_id = d.id WHERE d.label = 'Friday'`)
	if want := []string{"6:10:13"}; !slices.Equal(next, want) {
		t.Errorf("the next plan's IDs = %q, want %q", next, want)
	}
}
