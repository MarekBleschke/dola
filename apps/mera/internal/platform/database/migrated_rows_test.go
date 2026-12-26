package database_test

import (
	"database/sql"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/mera/migrations"
)

// databaseAt fills a new database at an earlier version with made-up rows.
func databaseAt(t *testing.T, version int, rows string) (path string, db *sql.DB) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "mera.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, script := range scriptsThrough(t, version) {
		exec(t, db, script)
	}
	exec(t, db, `INSERT INTO platform_schema (id, version) VALUES (1, `+strconv.Itoa(version)+`)`)
	exec(t, db, rows)
	return path, db
}

// migrateRows fills a database at an earlier version with made-up rows and runs the one
// migration after it, so that later ones make no difference. It returns the database, and
// every table's rows before and after, without the version. The rows after show only the
// columns that a table had before.
func migrateRows(t *testing.T, version int, rows string) (db *sql.DB, before, after map[string][]string) {
	t.Helper()
	_, db = databaseAt(t, version, rows)
	columns := columnsByTable(t, db)
	before = rowsByTable(t, db, columns)
	exec(t, db, scriptsThrough(t, version+1)[version+1])
	exec(t, db, `PRAGMA foreign_keys = ON`)
	after = rowsByTable(t, db, columns)
	delete(before, "platform_schema") // which holds the version
	delete(after, "platform_schema")
	return db, before, after
}

// migrated opens a database after bringing it to the newest version, as mera migrate does.
func migrated(t *testing.T, path string) *sql.DB {
	t.Helper()
	if _, err := database.Migrate(path); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	db, _, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// scriptsThrough returns the migration scripts from the baseline through a version, in order.
func scriptsThrough(t *testing.T, version int) []string {
	t.Helper()
	names, err := fs.Glob(migrations.Scripts, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	var scripts []string
	for _, name := range names {
		number, _, _ := strings.Cut(name, "-")
		if n, err := strconv.Atoi(number); err != nil {
			t.Fatal(err)
		} else if n > version {
			break
		}
		script, err := migrations.Scripts.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		scripts = append(scripts, string(script))
	}
	if len(scripts) != version+1 {
		t.Fatalf("%d scripts lead to version %d, want %d", len(scripts), version, version+1)
	}
	return scripts
}

// expectRowsKept fails for every table whose rows differ from those before the migration.
func expectRowsKept(t *testing.T, before, after map[string][]string) {
	t.Helper()
	for table, rows := range before {
		if !slices.Equal(after[table], rows) {
			t.Errorf("%s\n= %q, want %q", table, after[table], rows)
		}
	}
}

// columnsByTable returns the names of every table's columns.
func columnsByTable(t *testing.T, db *sql.DB) map[string][]string {
	t.Helper()
	columns := map[string][]string{}
	for _, table := range column(t, db, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`) {
		columns[table] = column(t, db, `SELECT name FROM pragma_table_info('`+table+`')`)
	}
	return columns
}

// rowsByTable returns every table's rows, each as JSON, in order. A table that known names
// shows only those columns, so that one that a later migration adds makes no difference.
func rowsByTable(t *testing.T, db *sql.DB, known map[string][]string) map[string][]string {
	t.Helper()
	rows := map[string][]string{}
	for table, names := range columnsByTable(t, db) {
		if before, ok := known[table]; ok {
			names = before
		}
		var columns []string
		for _, name := range names {
			columns = append(columns, `'`+name+`', "`+name+`"`)
		}
		rows[table] = column(t, db, `SELECT json_object(`+strings.Join(columns, ", ")+`) AS row FROM "`+table+`" ORDER BY row`)
	}
	return rows
}
