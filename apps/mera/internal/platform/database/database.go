// Package database describes Mera's one SQLite file, which every module keeps its
// tables in: its schema, its migrations, what to do about a file Mera refuses, and
// how stores share a transaction. The shared database package does the rest.
package database

import (
	"database/sql"
	_ "embed"
	"fmt"

	"github.com/MarekBleschke/dola/apps/mera/migrations"
	"github.com/MarekBleschke/dola/packages/database"
)

//go:embed schema.sql
var schema string

// backupsFolder is where mise run container:update keeps its backups.
const backupsFolder = "$XDG_DATA_HOME/mera/backups/ (default ~/.local/share/mera/backups/)"

var mera = database.App{
	Name:       "mera",
	Schema:     schema,
	Migrations: database.MustParseMigrations(migrations.Scripts),
	Advice: database.Advice{
		NotOurs: "A Mera database without a schema version is from before numbered migrations and can't be converted. " +
			"Move it away to start with a new one, or set MERA_DB to another path",
		Older: func(path string) string {
			return fmt.Sprintf("Bring it up to date with `mera migrate --db %s`, "+
				"or `mise run container:update` for the container", path)
		},
		Newer: "A newer mera migrated it: run that build with `mise run container:update`, " +
			"or restore a backup this build made from " + backupsFolder,
		MigrateNewer: "Run the newer build, or restore a backup made for this one from " + backupsFolder,
	},
}

// Open opens the database at path, creating it when no file is there, which created
// reports. It never migrates. See the shared App.Open for what it refuses.
func Open(path string) (db *sql.DB, created bool, err error) {
	db, created, err = mera.Open(path)
	if err != nil {
		return nil, false, err
	}
	// Serialize SQLite writes and avoid lock contention between connections. A query
	// outside the transaction in its context then waits for itself: see Connection.
	db.SetMaxOpenConns(1)
	return db, created, nil
}

// Check refuses the file at path as Open does, without opening it for use
// or creating it when it's missing, which is fs.ErrNotExist.
func Check(path string) error {
	return mera.Check(path)
}

// Migrate brings the database at path up to this build's version. Mera
// never calls it at startup: `mera migrate` does, when asked.
func Migrate(path string) (database.Migrated, error) {
	return mera.Migrate(path)
}

// Version is this build's schema version: the number of its last migration.
func Version() int {
	return mera.Version()
}

// Replay checks that the migrations reproduce schema.sql, for a test.
func Replay() error {
	return mera.Replay()
}
