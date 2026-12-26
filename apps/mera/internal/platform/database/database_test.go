package database_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
	shared "github.com/MarekBleschke/dola/packages/database"
)

// TestTheMigrationsReproduceTheSchema is what catches a change to schema.sql that
// has no migration, or a migration that gets it wrong.
func TestTheMigrationsReproduceTheSchema(t *testing.T) {
	if err := database.Replay(); err != nil {
		t.Fatalf("the baseline plus every migration doesn't reproduce schema.sql. "+
			"Add or fix a migration in migrations/:\n%v", err)
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`INSERT INTO ledger_former_notes (item_id, month, note) VALUES ('missing', '2026-01', 'Zwrot')`); err == nil {
		t.Error("a note of a missing snapshot item was stored")
	}
}

func TestADatabaseAtAnotherVersionIsRefusedAndLeftAlone(t *testing.T) {
	tests := map[string]struct {
		change string
		want   error
		advice string
	}{
		"newer":       {`UPDATE platform_schema SET version = version + 1`, shared.ErrDifferentVersion, "mera/backups/"},
		"older":       {`UPDATE platform_schema SET version = version - 1`, shared.ErrDifferentVersion, "mera migrate --db"},
		"unversioned": {`DROP TABLE platform_schema`, shared.ErrNotAppDatabase, "Move it away"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "mera.db")
			fresh, _, err := database.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := fresh.Close(); err != nil {
				t.Fatal(err)
			}
			raw, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := raw.Exec(tt.change); err != nil {
				t.Fatal(err)
			}
			if err := raw.Close(); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			db, _, err := database.Open(path)

			if !errors.Is(err, tt.want) {
				if db != nil {
					db.Close()
				}
				t.Fatalf("Open returned %v, want %v", err, tt.want)
			}
			if !strings.Contains(err.Error(), tt.advice) {
				t.Errorf("error does not contain %q: %v", tt.advice, err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Error("the database changed")
			}
			if files, _ := os.ReadDir(dir); len(files) != 1 {
				t.Errorf("files appeared beside the database: %v", files)
			}
		})
	}
}
