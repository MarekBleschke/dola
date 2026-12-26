package cli_test

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MarekBleschke/dola/packages/backend/cli"
	"github.com/MarekBleschke/dola/packages/database"
)

const (
	baseline = `CREATE TABLE platform_schema (id INTEGER PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL) STRICT;`
	jars     = `CREATE TABLE jars (name TEXT NOT NULL) STRICT;`
)

// pantry is a made-up app's database, at version 1.
var pantry = database.App{
	Name:   "pantry",
	Schema: baseline + jars,
	Migrations: database.MustParseMigrations(fstest.MapFS{
		"0000-baseline.sql": {Data: []byte(baseline)},
		"0001-jars.sql":     {Data: []byte(jars)},
	}),
}

// older is pantry before its last migration.
var older = database.App{
	Name:   "pantry",
	Schema: baseline,
	Migrations: database.MustParseMigrations(fstest.MapFS{
		"0000-baseline.sql": {Data: []byte(baseline)},
	}),
}

func made(t *testing.T, app database.App) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pantry.db")
	db, _, err := app.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func migration() cli.Migration {
	return cli.Migration{
		App:           "pantry",
		Migrate:       pantry.Migrate,
		DefaultDB:     func() (string, error) { return "", errors.New("no default in this test") },
		DefaultDBHelp: "data/pantry.db",
	}
}

func run(t *testing.T, m cli.Migration, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errs bytes.Buffer
	err = cli.Migrate(m, args, &out, &errs)
	return out.String(), errs.String(), err
}

func TestMigrateSaysWhichVersionsItMovedBetween(t *testing.T) {
	t.Setenv("PANTRY_DB", "")
	path := made(t, older)

	for _, want := range []string{
		"migrated " + path + " from version 0 to version 1\n",
		path + " is already at version 1, so there's nothing to migrate\n",
	} {
		if stdout, _, err := run(t, migration(), "--db", path); err != nil || stdout != want {
			t.Errorf("migrate printed %q, %v, want %q", stdout, err, want)
		}
	}
}

// packages/update reads this line, so its keys are a contract.
func TestMigrateJSONIsOneLine(t *testing.T) {
	t.Setenv("PANTRY_DB", "")
	path := made(t, older)

	stdout, _, err := run(t, migration(), "--json", "--db", path)

	if want := fmt.Sprintf(`{"db":%q,"from":0,"to":1}`+"\n", path); err != nil || stdout != want {
		t.Errorf("migrate --json printed %q, %v, want %q", stdout, err, want)
	}
}

func TestMigrateTakesTheFlagThenTheEnvironmentThenTheDefault(t *testing.T) {
	flagged, fromEnv, byDefault := made(t, pantry), made(t, pantry), made(t, pantry)
	m := migration()
	m.DefaultDB = func() (string, error) { return byDefault, nil }

	for _, tt := range []struct {
		env  string
		args []string
		want string
	}{
		{fromEnv, []string{"--db", flagged}, flagged},
		{fromEnv, nil, fromEnv},
		{"", nil, byDefault},
	} {
		t.Setenv("PANTRY_DB", tt.env)
		if stdout, _, err := run(t, m, tt.args...); err != nil || !strings.HasPrefix(stdout, tt.want+" ") {
			t.Errorf("migrate printed %q, %v, want it to use %s", stdout, err, tt.want)
		}
	}
}

func TestMigrateReturnsTheErrorOfAMissingDatabase(t *testing.T) {
	stdout, _, err := run(t, migration(), "--db", filepath.Join(t.TempDir(), "missing.db"))

	if !errors.Is(err, fs.ErrNotExist) || stdout != "" {
		t.Errorf("migrate printed %q, %v, want only %v", stdout, err, fs.ErrNotExist)
	}
}

func TestWrongMigrateArgumentsAreAUsageError(t *testing.T) {
	for name, args := range map[string][]string{
		"an unknown flag":   {"--nope"},
		"an extra argument": {"--db", "pantry.db", "0001-jars.sql"},
	} {
		t.Run(name, func(t *testing.T) {
			_, stderr, err := run(t, migration(), args...)

			if !errors.Is(err, cli.ErrUsage) || !strings.Contains(stderr, "usage: pantry migrate") {
				t.Errorf("migrate returned %v and printed %q, want %v and its usage", err, stderr, cli.ErrUsage)
			}
		})
	}
}

func TestMigrateHelpNamesTheAppsSettings(t *testing.T) {
	t.Setenv("PANTRY_DB", "")
	var stderr bytes.Buffer

	err := cli.Migrate(migration(), []string{"-h"}, io.Discard, &stderr)

	if !errors.Is(err, flag.ErrHelp) {
		t.Errorf("migrate -h returned %v, want %v", err, flag.ErrHelp)
	}
	for _, want := range []string{"usage: pantry migrate [--db <path>] [--json]", "env PANTRY_DB; default data/pantry.db", "-json"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("help does not contain %q:\n%s", want, stderr.String())
		}
	}
}
