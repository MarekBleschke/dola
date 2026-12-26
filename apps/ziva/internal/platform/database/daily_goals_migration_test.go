package database_test

import (
	"slices"
	"testing"
)

// TestDailyGoalsCarryOverAsTheSameEveryDay migrates a database on the schema
// before goals by weekday, holding two versions of the Daily goal.
func TestDailyGoalsCarryOverAsTheSameEveryDay(t *testing.T) {
	db := migrateLibrary(t, 4,
		`INSERT INTO intake_daily_goals (start_date, calories, protein, carbs, fat) VALUES
			('2026-12-05', 2000, 150, 200.5, 60), ('2026-12-12', 2800, 180, 330, 80)`,
	)

	kept := column(t, db, `SELECT concat_ws(':', start_date, weekday, calories, protein, carbs, fat) FROM intake_daily_goals ORDER BY start_date`)
	want := []string{"2026-12-05:0:2000.0:150.0:200.5:60.0", "2026-12-12:0:2800.0:180.0:330.0:80.0"}
	if !slices.Equal(kept, want) {
		t.Errorf("goals = %q, want %q", kept, want)
	}
}
