package database_test

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MarekBleschke/dola/packages/database"
)

const (
	// baseline is migration 0000 of the test app, library: its schema before loans.
	baseline = `CREATE TABLE platform_schema (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  version INTEGER NOT NULL
) STRICT;
CREATE TABLE authors (
  id   INTEGER PRIMARY KEY,
  name TEXT NOT NULL
) STRICT;
CREATE TABLE books (
  id        INTEGER PRIMARY KEY,
  author_id INTEGER NOT NULL REFERENCES authors (id) ON DELETE CASCADE,
  title     TEXT NOT NULL,
  is_lent   INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX books_author ON books (author_id);
CREATE UNIQUE INDEX books_one_lent ON books (is_lent) WHERE is_lent = 1;
INSERT INTO authors (id, name) VALUES (1, 'Lem');
`
	// loansTable is the loans table less its key, which loansKey adds.
	loansTable = `CREATE TABLE loans (
  id      INTEGER PRIMARY KEY,
  reader  TEXT NOT NULL,
  lent_at TEXT NOT NULL
) STRICT;`
	loansKey = `ALTER TABLE loans ADD COLUMN key TEXT;
CREATE UNIQUE INDEX loans_key ON loans (key);`
	// addLoans does what both do, in one script.
	addLoans = `CREATE TABLE loans (
  id      INTEGER PRIMARY KEY,
  reader  TEXT NOT NULL,
  lent_at TEXT NOT NULL,
  key     TEXT
) STRICT;
CREATE UNIQUE INDEX loans_key ON loans (key);`

	schema = baseline + addLoans
)

// library is an app with the given schema, and its migrations numbered from 0000.
func library(t *testing.T, schema string, scripts ...string) database.App {
	t.Helper()
	files := fstest.MapFS{}
	for i, script := range scripts {
		files[fmt.Sprintf("%04d-step.sql", i)] = &fstest.MapFile{Data: []byte(script)}
	}
	set, err := database.ParseMigrations(files)
	if err != nil {
		t.Fatal(err)
	}
	return database.App{Name: "library", Schema: schema, Migrations: set, Advice: database.Advice{
		NotOurs:      "Use another path",
		Older:        func(path string) string { return "Run library migrate " + path },
		Newer:        "Run the newer library",
		MigrateNewer: "Restore an older backup",
	}}
}

// open opens the app's database at path, which must succeed, and closes it at the
// end of the test.
func open(t *testing.T, app database.App, path string) (db *sql.DB, created bool) {
	t.Helper()
	db, created, err := app.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db, created
}

func rawSQLite(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func exec(t *testing.T, db *sql.DB, statement string) {
	t.Helper()
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
}

func closed(t *testing.T, db *sql.DB) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func column(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatal(err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return values
}

func assertColumn(t *testing.T, db *sql.DB, query string, want ...string) {
	t.Helper()
	if got := column(t, db, query); !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", query, got, want)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fileState is what a refusal must leave as it found: the content of a file and
// when it last changed.
type fileState struct {
	content  string
	modified time.Time
}

func snapshot(t *testing.T, dir string) map[string]fileState {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]fileState{}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = fileState{string(content), info.ModTime()}
	}
	return files
}

// outdatedAndOpen is a library database at version 0 holding a book.
func outdatedAndOpen(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, _ := open(t, library(t, baseline, baseline), path)
	exec(t, db, `INSERT INTO books (id, author_id, title) VALUES (1, 1, 'Solaris')`)
	return db
}

func outdated(t *testing.T, path string) {
	t.Helper()
	closed(t, outdatedAndOpen(t, path))
}

func stampedAs(version int) func(t *testing.T, path string) {
	return func(t *testing.T, path string) {
		t.Helper()
		db := outdatedAndOpen(t, path)
		exec(t, db, fmt.Sprintf(`UPDATE platform_schema SET version = %d`, version))
		closed(t, db)
	}
}

// crashedWith leaves a WAL-mode database as a crash does: what change did is
// committed to the -wal file and not yet folded back.
func crashedWith(prepare func(t *testing.T, path string), change string) func(t *testing.T, path string) {
	return func(t *testing.T, path string) {
		t.Helper()
		live := filepath.Join(t.TempDir(), "live.db")
		prepare(t, live)
		db := rawSQLite(t, live)
		db.SetMaxOpenConns(1)
		exec(t, db, `PRAGMA journal_mode = wal`)
		exec(t, db, `PRAGMA wal_autocheckpoint = 0`)
		exec(t, db, change)
		for _, suffix := range []string{"", "-wal"} {
			content, err := os.ReadFile(live + suffix)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, path+suffix, string(content))
		}
	}
}

func made(statements string) func(t *testing.T, path string) {
	return func(t *testing.T, path string) {
		t.Helper()
		db := rawSQLite(t, path)
		exec(t, db, statements)
		closed(t, db)
	}
}

func written(content string) func(t *testing.T, path string) {
	return func(t *testing.T, path string) {
		t.Helper()
		writeFile(t, path, content)
	}
}

// foreign are files that aren't the app's, or don't say which version they are.
var foreign = map[string]func(t *testing.T, path string){
	"another app's database":         made(`CREATE TABLE contacts (name TEXT)`),
	"another app's crashed database": crashedWith(made(`CREATE TABLE contacts (name TEXT)`), `INSERT INTO contacts VALUES ('only in the wal')`),
	"a version table with no row":    made(baseline),
	"a version table with a hash":    made(`CREATE TABLE platform_schema (id INTEGER PRIMARY KEY, hash TEXT); INSERT INTO platform_schema VALUES (1, 'cc13')`),
	"a text file":                    written("shopping list\n"),
	"an empty file":                  written(""),
	"a damaged database":             written("SQLite format 3\x00 and then nothing like a database"),
}

func TestAFreshDatabaseHasTheStartingRowsAndTheVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not", "yet", "there", "library.db")

	db, created := open(t, library(t, schema, baseline, addLoans), path)

	if !created {
		t.Error("created = false, want true")
	}
	assertColumn(t, db, `SELECT name FROM authors`, "Lem")
	assertColumn(t, db, `SELECT version FROM platform_schema`, "1")
}

func TestALaterOpenKeepsTheData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "what? 100% #mine żywność.db")
	app := library(t, schema, baseline, addLoans)
	db, _ := open(t, app, path)
	exec(t, db, `DELETE FROM authors`)
	closed(t, db)

	db, created := open(t, app, path)

	if created {
		t.Error("created = true, want false for an existing database")
	}
	assertColumn(t, db, `SELECT name FROM authors`)
}

func TestARelativePathIsResolved(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	open(t, library(t, schema, baseline, addLoans), "library.db")

	if _, err := os.Stat(filepath.Join(dir, "library.db")); err != nil {
		t.Errorf("database file: %v", err)
	}
}

func TestAFailedCreationLeavesNoFile(t *testing.T) {
	dir := t.TempDir()

	_, _, err := library(t, "NOT SQL", baseline).Open(filepath.Join(dir, "library.db"))

	if err == nil {
		t.Fatal("Open returned nil")
	}
	if files := snapshot(t, dir); len(files) != 0 {
		t.Errorf("files stayed behind: %v", files)
	}
}

func TestEveryConnectionHasTheSharedSettings(t *testing.T) {
	db, _ := open(t, library(t, schema, baseline, addLoans), filepath.Join(t.TempDir(), "library.db"))
	for range 2 {
		conn, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		for pragma, want := range map[string]string{"foreign_keys": "1", "journal_mode": "wal", "busy_timeout": "5000"} {
			var got string
			if err := conn.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("%s = %s, want %s", pragma, got, want)
			}
		}
	}
}

func TestAFileOpenWillNotUseIsRefusedAndLeftAlone(t *testing.T) {
	type refusal struct {
		prepare func(t *testing.T, path string)
		want    error
		advice  []string
	}
	tests := map[string]refusal{
		"a newer version": {stampedAs(2), database.ErrDifferentVersion,
			[]string{"version 2", "version 1", "Run the newer library"}},
		"an older version": {stampedAs(0), database.ErrDifferentVersion,
			[]string{"version 0", "version 1", "Run library migrate "}},
	}
	for name, prepare := range foreign {
		tests[name] = refusal{prepare, database.ErrNotAppDatabase, []string{"isn't a library database", "Use another path"}}
	}
	app := library(t, schema, baseline, addLoans)
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "library.db")
			tt.prepare(t, path)
			before := snapshot(t, dir)

			db, _, err := app.Open(path)
			if db != nil {
				db.Close()
			}

			for _, err := range []error{err, app.Check(path)} {
				if !errors.Is(err, tt.want) {
					t.Fatalf("refused with %v, want %v", err, tt.want)
				}
				for _, text := range append([]string{path}, tt.advice...) {
					if !strings.Contains(err.Error(), text) {
						t.Errorf("error does not contain %q: %v", text, err)
					}
				}
			}
			if after := snapshot(t, dir); !maps.Equal(before, after) {
				t.Errorf("files changed:\nbefore %v\nafter  %v", before, after)
			}
		})
	}
}

func TestCheckAcceptsACurrentDatabaseAndCreatesNothing(t *testing.T) {
	app := library(t, schema, baseline, addLoans)
	path := filepath.Join(t.TempDir(), "library.db")

	if err := app.Check(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Check of a missing file = %v, want fs.ErrNotExist", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file appeared: %v", err)
	}

	open(t, app, path)
	if err := app.Check(path); err != nil {
		t.Errorf("Check of a current database = %v, want nil", err)
	}
}

func TestClosingMakesTheFileACompleteBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.db")
	app := library(t, schema, baseline, addLoans)
	db, _ := open(t, app, path)
	exec(t, db, `INSERT INTO authors (name) VALUES ('Dukaj')`)
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatalf("the writes didn't go through a WAL: %v", err)
	}

	closed(t, db)

	files := snapshot(t, dir)
	if len(files) != 1 {
		t.Errorf("files = %v, want only library.db", files)
	}
	copied := filepath.Join(t.TempDir(), "backup.db")
	writeFile(t, copied, files["library.db"].content)
	restored, _ := open(t, app, copied)
	assertColumn(t, restored, `SELECT name FROM authors ORDER BY id`, "Lem", "Dukaj")
}
