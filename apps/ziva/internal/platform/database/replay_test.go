package database_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

// TestTheMigrationsReproduceTheSchema is what catches a change to schema.sql
// that has no migration, or a migration that gets it wrong.
func TestTheMigrationsReproduceTheSchema(t *testing.T) {
	if err := database.Replay(); err != nil {
		t.Fatalf("the baseline plus every migration doesn't reproduce schema.sql. "+
			"Add or fix a migration in migrations/:\n%v", err)
	}
}
