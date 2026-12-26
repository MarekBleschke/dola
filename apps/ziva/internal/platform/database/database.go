// Package database describes ziva's one SQLite file, which every module keeps its
// tables in: its schema, its migrations and what to do about a file ziva refuses.
// The shared database package does the rest.
package database

import (
	"database/sql"
	_ "embed"
	"fmt"

	"github.com/MarekBleschke/dola/apps/ziva/migrations"
	"github.com/MarekBleschke/dola/packages/database"
)

//go:embed schema.sql
var schema string

// backupsFolder is where mise run container:update keeps its backups.
const backupsFolder = "$XDG_DATA_HOME/ziva/backups/ (default ~/.local/share/ziva/backups/)"

var ziva = database.App{
	Name:       "ziva",
	Schema:     schema,
	Migrations: database.MustParseMigrations(migrations.Scripts),
	Advice: database.Advice{
		NotOurs: "Point --db at another path, or move the file away",
		Older: func(path string) string {
			return fmt.Sprintf("Bring it up to date with `ziva migrate --db %s`, "+
				"or `mise run container:update` for the container", path)
		},
		Newer: "A newer ziva migrated it: run that build with `mise run container:update`, " +
			"or restore a backup this build made from " + backupsFolder,
		MigrateNewer: "Run the newer build, or restore a backup made for this one from " + backupsFolder,
	},
}

// Version is this binary's schema version: the number of its last migration.
func Version() int {
	return ziva.Version()
}

// Open opens the database at path, creating it when no file is there. created
// says it did. See the shared App.Open for what it refuses.
func Open(path string) (db *sql.DB, created bool, err error) {
	return ziva.Open(path)
}

// Migrate brings the database at path up to this binary's version. ziva never
// calls it at startup: `ziva migrate` does, when asked.
func Migrate(path string) (database.Migrated, error) {
	return ziva.Migrate(path)
}

// Replay checks that the migrations reproduce schema.sql, for a test.
func Replay() error {
	return ziva.Replay()
}
