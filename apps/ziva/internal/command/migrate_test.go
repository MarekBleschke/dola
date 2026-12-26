package command_test

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/command"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/ziva/migrations"
	"github.com/MarekBleschke/dola/packages/backend/cli"
	shared "github.com/MarekBleschke/dola/packages/database"
)

// freshDatabase is a database ziva made, closed.
func freshDatabase(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ziva.db")
	db, _, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func change(t *testing.T, path string, statements ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
}

// baseline is the schema at version 0.
func baseline(t *testing.T) string {
	t.Helper()
	script, err := migrations.Scripts.ReadFile("0000-baseline.sql")
	if err != nil {
		t.Fatal(err)
	}
	return string(script)
}

// olderDatabase is a ziva database at version 0, closed.
func olderDatabase(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ziva.db")
	change(t, path, baseline(t), `INSERT INTO platform_schema (id, version) VALUES (1, 0)`)
	return path
}

func content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestADatabaseAtAnotherVersionStopsTheStartAndIsLeftAlone(t *testing.T) {
	version := database.Version()
	tests := []struct {
		name    string
		prepare func(t *testing.T) string
		want    []string
	}{
		{"newer", func(t *testing.T) string {
			path := freshDatabase(t)
			change(t, path, fmt.Sprintf(`UPDATE platform_schema SET version = %d`, version+1))
			return path
		}, []string{fmt.Sprintf("version %d", version+1), fmt.Sprintf("version %d", version), "mise run container:update"}},
		{"older", func(t *testing.T) string {
			path := freshDatabase(t)
			change(t, path, fmt.Sprintf(`UPDATE platform_schema SET version = %d`, version-1))
			return path
		}, []string{fmt.Sprintf("version %d", version-1), fmt.Sprintf("version %d", version), "ziva migrate", "mise run container:update"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			path := tt.prepare(t)
			before := content(t, path)

			err := command.Run(t.Context(), []string{"--addr", "127.0.0.1:0", "--db", path}, io.Discard, io.Discard, fstest.MapFS{})

			if !errors.Is(err, shared.ErrDifferentVersion) {
				t.Fatalf("Run returned %v, want %v", err, shared.ErrDifferentVersion)
			}
			for _, text := range tt.want {
				if !strings.Contains(err.Error(), text) {
					t.Errorf("error does not contain %q: %v", text, err)
				}
			}
			if content(t, path) != before {
				t.Error("the database changed")
			}
		})
	}
}

func TestADatabaseWithoutAVersionIsRefusedAndLeftAlone(t *testing.T) {
	clearConfigEnv(t)
	path := freshDatabase(t)
	change(t, path,
		`DROP TABLE platform_schema`,
		`CREATE TABLE platform_schema (id INTEGER PRIMARY KEY CHECK (id = 1), hash TEXT NOT NULL) STRICT`,
		`INSERT INTO platform_schema VALUES (1, 'cc13718a61666b905c9b1f8b0f1f75d14b0679fb9b967fa14d68eb3cbd48ffe5')`)
	before := content(t, path)

	starting := command.Run(t.Context(), []string{"--addr", "127.0.0.1:0", "--db", path}, io.Discard, io.Discard, fstest.MapFS{})
	_, migrating := runMigrate(t, "--db", path)

	for _, err := range []error{starting, migrating} {
		if !errors.Is(err, shared.ErrNotAppDatabase) || !strings.Contains(err.Error(), "Point --db at another path") {
			t.Errorf("returned %v, want %v with advice", err, shared.ErrNotAppDatabase)
		}
	}
	if content(t, path) != before {
		t.Error("the database changed")
	}
}

func TestMigrateRefusesANewerDatabaseAndPointsAtTheBackups(t *testing.T) {
	clearConfigEnv(t)
	path := freshDatabase(t)
	change(t, path, fmt.Sprintf(`UPDATE platform_schema SET version = %d`, database.Version()+1))
	before := content(t, path)

	_, err := runMigrate(t, "--db", path)

	if !errors.Is(err, shared.ErrNewerVersion) || !strings.Contains(err.Error(), "ziva/backups/") {
		t.Errorf("migrate returned %v, want %v naming the backups", err, shared.ErrNewerVersion)
	}
	if content(t, path) != before {
		t.Error("the database changed")
	}
}

func runMigrate(t *testing.T, args ...string) (stdout string, err error) {
	t.Helper()
	var out bytes.Buffer
	err = command.Run(t.Context(), append([]string{"migrate"}, args...), &out, io.Discard, fstest.MapFS{})
	return out.String(), err
}

func TestMigrateBringsAnOlderDatabaseUpToDate(t *testing.T) {
	clearConfigEnv(t)
	path := olderDatabase(t)

	stdout, err := runMigrate(t, "--db", path)

	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, text := range []string{path, "from version 0", fmt.Sprintf("version %d", database.Version())} {
		if !strings.Contains(stdout, text) {
			t.Errorf("stdout does not contain %q: %s", text, stdout)
		}
	}
	db, _, err := database.Open(path)
	if err != nil {
		t.Fatalf("ziva won't start on the migrated database: %v", err)
	}
	db.Close()
}

func TestMigrateReportsACurrentDatabase(t *testing.T) {
	clearConfigEnv(t)
	path := freshDatabase(t)
	before := content(t, path)

	stdout, err := runMigrate(t, "--db", path)

	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if want := fmt.Sprintf("%s is already at version %d", path, database.Version()); !strings.Contains(stdout, want) {
		t.Errorf("stdout does not contain %q: %s", want, stdout)
	}
	if content(t, path) != before {
		t.Error("the database changed")
	}
}

func TestMigrateTakesTheDatabaseFromTheEnvironment(t *testing.T) {
	clearConfigEnv(t)
	path := olderDatabase(t)
	t.Setenv("ZIVA_DB", path)

	stdout, err := runMigrate(t)

	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if !strings.Contains(stdout, path) {
		t.Errorf("stdout does not name %s: %s", path, stdout)
	}
}

func TestMigrateRefusesAMissingDatabaseWithoutCreatingIt(t *testing.T) {
	clearConfigEnv(t)
	path := filepath.Join(t.TempDir(), "ziva.db")

	_, err := runMigrate(t, "--db", path)

	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("migrate returned %v, want %v", err, fs.ErrNotExist)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file appeared: %v", err)
	}
}

func TestMigrateWithWrongArgumentsIsAUsageError(t *testing.T) {
	for name, args := range map[string][]string{
		"an unknown flag": {"--nope"},
		"a script":        {"--db", "ziva.db", "0001-lists.sql"},
	} {
		t.Run(name, func(t *testing.T) {
			clearConfigEnv(t)

			_, err := runMigrate(t, args...)

			if !errors.Is(err, cli.ErrUsage) {
				t.Errorf("migrate returned %v, want %v", err, cli.ErrUsage)
			}
		})
	}
}

// The preview and update tools read this line, so its keys are a contract.
func TestMigrateJSONReportsTheVersionsOnOneLine(t *testing.T) {
	version := database.Version()
	tests := []struct {
		name    string
		prepare func(t *testing.T) string
		want    string
	}{
		{"current", freshDatabase, `{"db":%q,"from":%d,"to":%d}` + "\n"},
		{"older", olderDatabase, `{"db":%q,"from":0,"to":%[3]d}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			path := tt.prepare(t)

			stdout, err := runMigrate(t, "--json", "--db", path)

			if err != nil {
				t.Fatalf("migrate: %v", err)
			}
			if want := fmt.Sprintf(tt.want, path, version, version); stdout != want {
				t.Errorf("stdout = %s, want %s", stdout, want)
			}
		})
	}
}
