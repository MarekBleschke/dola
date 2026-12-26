package database_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MarekBleschke/dola/packages/database"
)

func migrate(t *testing.T, app database.App, path string) database.Migrated {
	t.Helper()
	migrated, err := app.Migrate(path)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return migrated
}

func TestPendingMigrationsRunInOrderAndKeepTheData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	outdated(t, path)
	app := library(t, schema, baseline, loansTable, loansKey)

	migrated := migrate(t, app, path)

	if want := (database.Migrated{From: 0, To: 2}); migrated != want {
		t.Errorf("Migrate = %+v, want %+v", migrated, want)
	}
	db, _ := open(t, app, path)
	assertColumn(t, db, `SELECT title FROM books`, "Solaris")
	exec(t, db, `INSERT INTO loans (reader, lent_at, key) VALUES ('Ijon', '2026-12-15', 'k')`)
}

func TestOnlyThePendingMigrationsRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	db := outdatedAndOpen(t, path)
	exec(t, db, loansTable)
	exec(t, db, `UPDATE platform_schema SET version = 1`)
	closed(t, db)

	migrated := migrate(t, library(t, schema, baseline, loansTable, loansKey), path)

	if want := (database.Migrated{From: 1, To: 2}); migrated != want {
		t.Errorf("Migrate = %+v, want %+v", migrated, want)
	}
}

func TestMigratingTakesNoBackup(t *testing.T) {
	dir := t.TempDir()
	outdated(t, filepath.Join(dir, "library.db"))

	migrate(t, library(t, schema, baseline, addLoans), filepath.Join(dir, "library.db"))

	if files := snapshot(t, dir); len(files) != 1 {
		t.Errorf("files = %v, want only library.db", files)
	}
}

// asLoans is addLoans with one thing wrong.
func asLoans(old, new string) string {
	return strings.Replace(addLoans, old, new, 1)
}

// rebuiltBooks is addLoans plus a books table with another author column.
func rebuiltBooks(authorColumn string) string {
	return addLoans + `
CREATE TABLE books_new (
  id        INTEGER PRIMARY KEY,
  ` + authorColumn + `,
  title     TEXT NOT NULL,
  is_lent   INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO books_new SELECT * FROM books;
DROP TABLE books;
ALTER TABLE books_new RENAME TO books;
CREATE INDEX books_author ON books (author_id);
CREATE UNIQUE INDEX books_one_lent ON books (is_lent) WHERE is_lent = 1;`
}

// assertUnmigrated checks the database is as outdated left it.
func assertUnmigrated(t *testing.T, path string) {
	t.Helper()
	db := rawSQLite(t, path)
	assertColumn(t, db, `SELECT version FROM platform_schema`, "0")
	assertColumn(t, db, `SELECT title FROM books`, "Solaris")
	assertColumn(t, db, `SELECT name FROM sqlite_schema WHERE name = 'loans'`)
}

func TestAResultThatDiffersFromTheSchemaIsRolledBackAndTheDifferencePrinted(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   string
	}{
		{"a missing table", ``, "- table loans"},
		{"an extra table", addLoans + `CREATE TABLE shelves (id INTEGER PRIMARY KEY) STRICT;`, "+ table shelves"},
		{"a table no longer strict", asLoans(") STRICT", ")"), "table loans"},
		{"a missing column", asLoans("  lent_at TEXT NOT NULL,\n", "  note TEXT,\n"), "- column loans.lent_at"},
		{"an extra column", addLoans + `ALTER TABLE loans ADD COLUMN note TEXT;`, "+ column loans.note"},
		{"a column of another type", asLoans("lent_at TEXT", "lent_at INTEGER"), "column loans.lent_at"},
		{"a column that may be null", asLoans("reader  TEXT NOT NULL", "reader  TEXT"), "column loans.reader"},
		{"a column with another default", asLoans("lent_at TEXT NOT NULL", "lent_at TEXT NOT NULL DEFAULT 'now'"), "column loans.lent_at"},
		{"a missing index", addLoans + `DROP INDEX books_author;`, "- index books_author"},
		{"an extra index", addLoans + `CREATE INDEX loans_reader ON loans (reader);`, "+ index loans_reader"},
		{"an index on another column", addLoans + `DROP INDEX books_author; CREATE INDEX books_author ON books (title);`, "index books_author"},
		{"a partial index with another condition", addLoans + `DROP INDEX books_one_lent;
CREATE UNIQUE INDEX books_one_lent ON books (is_lent) WHERE is_lent = 2;`, "index books_one_lent"},
		{"a missing foreign key", rebuiltBooks("author_id INTEGER NOT NULL"), "- foreign key books.author_id"},
		{"a foreign key with another action", rebuiltBooks("author_id INTEGER NOT NULL REFERENCES authors (id) ON DELETE RESTRICT"), "foreign key books.author_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "library.db")
			outdated(t, path)
			app := library(t, schema, baseline, `UPDATE books SET title = 'Changed';`+tt.script)

			_, err := app.Migrate(path)

			assertMismatch(t, err, tt.want)
			assertUnmigrated(t, path)
			assertMismatch(t, app.Replay(), tt.want)
		})
	}
}

func assertMismatch(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, database.ErrSchemaMismatch) {
		t.Fatalf("got %v, want ErrSchemaMismatch", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error does not contain %q: %v", want, err)
	}
}

func TestAFailingScriptInTheMiddleLeavesTheDatabaseUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	outdated(t, path)
	app := library(t, schema, baseline, addLoans+`UPDATE books SET title = 'Changed';`, `NOT SQL;`, `-- nothing`)

	_, err := app.Migrate(path)

	if err == nil || !strings.Contains(err.Error(), "0002-step.sql") {
		t.Errorf("Migrate returned %v, want an error naming the script", err)
	}
	assertUnmigrated(t, path)
}

func TestAScriptCannotManageTheTransactionItself(t *testing.T) {
	for _, statement := range []string{"COMMIT", "END", "ROLLBACK", "BEGIN"} {
		t.Run(statement, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "library.db")
			outdated(t, path)

			_, err := library(t, schema, baseline, `UPDATE books SET title = 'Changed'; `+statement+`; `+addLoans).Migrate(path)

			if !errors.Is(err, database.ErrScriptTransaction) {
				t.Fatalf("Migrate returned %v, want ErrScriptTransaction", err)
			}
			assertUnmigrated(t, path)
		})
	}
}

func TestRebuildingATableKeepsTheRowsThatReferenceIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	outdated(t, path)
	script := addLoans + `
CREATE TABLE authors_new (id INTEGER PRIMARY KEY, name TEXT NOT NULL) STRICT;
INSERT INTO authors_new SELECT * FROM authors;
DROP TABLE authors;
ALTER TABLE authors_new RENAME TO authors;`

	migrate(t, library(t, schema, baseline, script), path)

	assertColumn(t, rawSQLite(t, path), `SELECT title FROM books`, "Solaris")
}

func TestAScriptThatBreaksAForeignKeyIsRolledBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	outdated(t, path)

	_, err := library(t, schema, baseline, addLoans+`UPDATE books SET author_id = 404;`).Migrate(path)

	if !errors.Is(err, database.ErrBrokenForeignKeys) {
		t.Fatalf("Migrate returned %v, want ErrBrokenForeignKeys", err)
	}
	if !strings.Contains(err.Error(), "books") {
		t.Errorf("error does not name the table: %v", err)
	}
	assertUnmigrated(t, path)
}

func TestTheVersionIsStampedEvenIfAScriptEmptiedItsTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	outdated(t, path)

	migrate(t, library(t, schema, baseline, addLoans+`DELETE FROM platform_schema;`), path)

	assertColumn(t, rawSQLite(t, path), `SELECT version FROM platform_schema`, "1")
}

func TestWhatACrashLeftInTheWALIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	crashedWith(outdated, `UPDATE books SET title = 'Only in the wal'`)(t, path)

	migrate(t, library(t, schema, baseline, addLoans), path)

	assertColumn(t, rawSQLite(t, path), `SELECT title FROM books`, "Only in the wal")
}

func TestAMigrationACrashCutOffBeforeItsVersionReachedTheMainFileIsNotRunTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	crashedWith(outdated, addLoans+`UPDATE platform_schema SET version = 1;`)(t, path)

	migrated := migrate(t, library(t, schema, baseline, addLoans), path)

	if !migrated.Current() || migrated.To != 1 {
		t.Errorf("Migrate = %+v, want already current at 1", migrated)
	}
	assertColumn(t, rawSQLite(t, path), `SELECT version FROM platform_schema`, "1")
}

func TestACurrentDatabaseIsReportedAndLeftAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.db")
	app := library(t, schema, baseline, `DROP TABLE loans`)
	db, _ := open(t, app, path)
	closed(t, db)
	before := snapshot(t, dir)

	migrated := migrate(t, app, path)

	if want := (database.Migrated{From: 1, To: 1}); migrated != want || !migrated.Current() {
		t.Errorf("Migrate = %+v, want %+v and current", migrated, want)
	}
	if after := snapshot(t, dir); !maps.Equal(before, after) {
		t.Errorf("files changed:\nbefore %v\nafter  %v", before, after)
	}
}

func TestAFileMigrateWillNotTouchIsRefusedAndLeftAlone(t *testing.T) {
	type refusal struct {
		prepare func(t *testing.T, path string)
		want    error
		advice  []string
	}
	tests := map[string]refusal{
		"a newer version": {stampedAs(5), database.ErrNewerVersion, []string{"version 5", "version 1", "Restore an older backup"}},
	}
	for name, prepare := range foreign {
		tests[name] = refusal{prepare, database.ErrNotAppDatabase, []string{"isn't a library database"}}
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "library.db")
			tt.prepare(t, path)
			before := snapshot(t, dir)

			_, err := library(t, schema, baseline, addLoans).Migrate(path)

			if !errors.Is(err, tt.want) {
				t.Fatalf("Migrate returned %v, want %v", err, tt.want)
			}
			for _, text := range append([]string{path}, tt.advice...) {
				if !strings.Contains(err.Error(), text) {
					t.Errorf("error does not contain %q: %v", text, err)
				}
			}
			if after := snapshot(t, dir); !maps.Equal(before, after) {
				t.Errorf("files changed:\nbefore %v\nafter  %v", before, after)
			}
		})
	}
}

func TestAMissingDatabaseIsRefusedAndNotCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")

	_, err := library(t, schema, baseline, addLoans).Migrate(path)

	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Migrate returned %v, want fs.ErrNotExist", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file appeared: %v", err)
	}
}

func TestReplayPassesWhenTheMigrationsReproduceTheSchema(t *testing.T) {
	if err := library(t, schema, baseline, loansTable, loansKey).Replay(); err != nil {
		t.Errorf("Replay = %v, want nil", err)
	}
}

func TestASetThatIsNotNumberedFromZeroWithoutGapsIsRefused(t *testing.T) {
	tests := map[string][]string{
		"no baseline":    {"0001-lists.sql"},
		"a gap":          {"0000-baseline.sql", "0002-lists.sql"},
		"a clash":        {"0000-baseline.sql", "0001-lists.sql", "0001-keys.sql"},
		"an odd name":    {"0000-baseline.sql", "1-lists.sql"},
		"no migrations":  {},
		"capital letter": {"0000-Baseline.sql"},
	}
	for name, files := range tests {
		t.Run(name, func(t *testing.T) {
			fsys := fstest.MapFS{"README.md": {Data: []byte("not a migration")}}
			for _, file := range files {
				fsys[file] = &fstest.MapFile{Data: []byte("-- a script")}
			}

			if set, err := database.ParseMigrations(fsys); err == nil {
				t.Errorf("ParseMigrations = %v, want an error", set)
			}
		})
	}
}
