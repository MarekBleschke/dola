// Package database owns the lifecycle of an app's SQLite file: creating it from
// the app's schema, carrying it forward with the app's numbered migrations, and
// refusing any file at another version. An app describes itself with an App and
// keeps its schema, migrations, commands and printed text. See README.md.
package database

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // the pure-Go driver, registered as "sqlite"
)

// App is an app's description of its database.
type App struct {
	// Name is the app's name, as its errors spell it.
	Name string
	// Schema is the whole current schema as SQL, with any rows a fresh database
	// starts with. It must create the version table; see README.md.
	Schema string
	// Migrations carry a database from any earlier version to Schema.
	Migrations Migrations
	// Advice ends the errors that refuse a file.
	Advice Advice
}

// Advice tells the person running the app what to do about a refused file, each
// as one or more sentences without the final full stop.
type Advice struct {
	// NotOurs is for a file that isn't a database of the app's, or has no version.
	NotOurs string
	// Older is for opening the database at path, which needs migrating first.
	Older func(path string) string
	// Newer is for opening a database that a newer build migrated.
	Newer string
	// MigrateNewer is for migrating a database that a newer build migrated.
	MigrateNewer string
}

// connectionPragmas apply to every connection. SQLite turns foreign keys off
// unless told otherwise, and only for the connection that asks.
const connectionPragmas = "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(wal)"

// sqliteHeader starts every SQLite database file.
const sqliteHeader = "SQLite format 3\x00"

var (
	// ErrNotAppDatabase refuses a file that isn't a database of the app's, or has
	// no version.
	ErrNotAppDatabase = errors.New("not a database of this app")
	// ErrDifferentVersion refuses to open a database at another schema version than
	// the app's.
	ErrDifferentVersion = errors.New("database at another schema version")
	// ErrNewerVersion refuses to migrate a database that a newer build migrated.
	ErrNewerVersion = errors.New("database newer than this build")
)

// refusal is an error whose message names the app and the file. errors.Is finds
// its kind, one of the errors above.
type refusal struct {
	kind    error
	message string
}

func (r *refusal) Error() string { return r.message }
func (r *refusal) Unwrap() error { return r.kind }

func refuse(kind error, format string, args ...any) error {
	return &refusal{kind, fmt.Sprintf(format, args...)}
}

// notOurs refuses the file at path as not one of the app's.
func (a App) notOurs(path string) error {
	return refuse(ErrNotAppDatabase, "%s isn't a %s database, and %s won't write to it. %s", path, a.Name, a.Name, a.Advice.NotOurs)
}

// Version is the schema version of this build of the app: the number of its last
// migration.
func (a App) Version() int {
	return a.Migrations.Version()
}

// Open opens the database at path, creating it when no file is there. created
// says it did. It refuses a file that isn't the app's, or is at another version,
// with ErrNotAppDatabase or ErrDifferentVersion, and leaves that file as it found
// it. It never migrates.
func (a App) Open(path string) (db *sql.DB, created bool, err error) {
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, false, fmt.Errorf("finding the database: %w", err)
	}
	switch _, err := os.Stat(path); {
	case errors.Is(err, fs.ErrNotExist):
		if err := a.create(path); err != nil {
			return nil, false, fmt.Errorf("creating %s: %w", path, err)
		}
		created = true
	case err != nil:
		return nil, false, fmt.Errorf("opening %s: %w", path, err)
	default:
		if err := a.Check(path); err != nil {
			return nil, false, err
		}
	}
	db, err = connect(path, connectionPragmas)
	if err != nil {
		return nil, false, fmt.Errorf("opening %s: %w", path, err)
	}
	return db, created, nil
}

// Check refuses the file at path as Open does, without opening it for use or
// creating it when it's missing, which is fs.ErrNotExist.
func (a App) Check(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("finding the database: %w", err)
	}
	stored, err := a.storedVersion(path)
	if err != nil {
		return err
	}
	want := a.Version()
	if stored == want {
		return nil
	}
	advice := a.Advice.Newer
	if stored < want {
		advice = a.Advice.Older(path)
	}
	return refuse(ErrDifferentVersion,
		"%s isn't at this %s's schema version, so %s won't start on it: it has version %d and this %s needs version %d. %s",
		path, a.Name, a.Name, stored, a.Name, want, advice)
}

// storedVersion reads the version of the file at path, refusing with
// ErrNotAppDatabase a file that has none. Even a read-only connection can recover
// a WAL or leave -shm and -wal files behind, so it reads the file as immutable,
// which ignores a -wal file too. That's safe for the version, which is folded into
// the main file when a database is created or migrated.
func (a App) storedVersion(path string) (version int, err error) {
	sqlite, err := hasSQLiteHeader(path)
	if err != nil {
		return 0, fmt.Errorf("opening %s: %w", path, err)
	}
	if !sqlite {
		return 0, a.notOurs(path)
	}

	db, err := sql.Open("sqlite", uri(path, "immutable=1"))
	if err != nil {
		return 0, fmt.Errorf("opening %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	version, err = readVersion(db)
	if err != nil {
		return 0, fmt.Errorf("%w (%v)", a.notOurs(path), err)
	}
	return version, nil
}

type queryer interface {
	QueryRow(query string, args ...any) *sql.Row
}

// readVersion reads platform_schema's version.
func readVersion(db queryer) (version int, err error) {
	err = db.QueryRow(`SELECT version FROM platform_schema`).Scan(&version)
	return version, err
}

func hasSQLiteHeader(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	header := make([]byte, len(sqliteHeader))
	switch _, err := io.ReadFull(file, header); {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return false, nil
	case err != nil:
		return false, err
	}
	return string(header) == sqliteHeader, nil
}

// connect opens the file for use, connecting once to surface any failure now.
func connect(path, pragmas string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", uri(path, pragmas))
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

// uri spells path as a SQLite URI, so that no character in it reads as a query.
func uri(path, query string) string {
	return (&url.URL{Scheme: "file", Path: path, RawQuery: query}).String()
}

// create builds the database under a temporary name and moves it into place
// whole, so a start that fails halfway can't leave a file later starts refuse.
func (a App) create(path string) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, filepath.Base(path)+".new-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(file.Name()))
		}
	}()
	if err := file.Close(); err != nil {
		return err
	}
	if err := a.applySchema(file.Name()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// applySchema runs the schema in one transaction and stamps it with the
// app's version, which needs no migrations. Closing the only connection
// folds the WAL back in, which leaves one file to move.
func (a App) applySchema(path string) (err error) {
	db, err := connect(path, connectionPragmas)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(a.Schema); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO platform_schema (id, version) VALUES (1, ?)`, a.Version()); err != nil {
		return err
	}
	return tx.Commit()
}
