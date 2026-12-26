package database

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"modernc.org/sqlite"
)

var (
	// ErrSchemaMismatch rolls back migrations whose result isn't this schema.
	ErrSchemaMismatch = errors.New("the migrations' result doesn't match schema.sql, so they were rolled back")
	// ErrScriptTransaction refuses a script that would end the transaction it runs in.
	ErrScriptTransaction = errors.New("a migration may not BEGIN, COMMIT or ROLLBACK: it already runs in one transaction, so they were rolled back")
	// ErrBrokenForeignKeys rolls back migrations that left rows pointing at nothing.
	ErrBrokenForeignKeys = errors.New("the migrations left rows with broken foreign keys, so they were rolled back")
)

// migrationPragmas leave foreign keys off, as SQLite's own recipe for changing a
// table says to: with them on, dropping a table to rebuild it would run its
// cascades and delete the rows that reference it. They can't be turned off inside
// a script, where the pragma does nothing in a transaction, so apply checks
// them itself instead.
const migrationPragmas = "_pragma=busy_timeout(5000)&_pragma=foreign_keys(0)&_pragma=journal_mode(wal)"

// brokenForeignKeys gives one line per table and parent with rows that break a
// foreign key.
const brokenForeignKeys = `SELECT format('%s: %d rows point at nothing in %s', "table", count(*), parent)
  FROM pragma_foreign_key_check GROUP BY "table", parent`

// Migrated says what Migrate did.
type Migrated struct {
	// From is the version the database was at.
	From int
	// To is the version it is at now: From when it was already current.
	To int
}

// Current says the database needed nothing.
func (m Migrated) Current() bool {
	return m.From == m.To
}

// Migrate brings the database at path up to the app's version by running every
// pending script, in order, in one transaction. It commits only when the result
// matches Schema and no foreign key is broken, and stamps the new version.
// Otherwise it rolls everything back and says why.
//
// It refuses a missing file, a file that isn't the app's and a database from a
// newer build, and leaves them as it found them. A database that is already
// current is left alone too. It takes no backup: that is for the caller.
//
// Call it only when asked to, never at startup.
func (a App) Migrate(path string) (migrated Migrated, err error) {
	path, err = filepath.Abs(path)
	if err != nil {
		return Migrated{}, fmt.Errorf("finding the database: %w", err)
	}
	stored, err := a.storedVersion(path)
	if err != nil {
		return Migrated{}, err
	}
	if migrated, done, err := a.assess(path, stored); done || err != nil {
		return migrated, err
	}

	db, err := connect(path, migrationPragmas)
	if err != nil {
		return Migrated{}, fmt.Errorf("opening %s: %w", path, err)
	}
	// Closing the only connection folds the WAL back in, which puts the new
	// version in the main file, the one the check at startup reads.
	defer func() { err = errors.Join(err, db.Close()) }()

	// A crash can leave a finished migration's stamp in the -wal file, which
	// only a real connection reads.
	stored, err = readVersion(db)
	if err != nil {
		return Migrated{}, fmt.Errorf("reading the version of %s: %w", path, err)
	}
	if migrated, done, err := a.assess(path, stored); done || err != nil {
		return migrated, err
	}
	migrated = Migrated{From: stored, To: a.Version()}
	if err := a.apply(db, stored); err != nil {
		return Migrated{}, fmt.Errorf("migrating %s from version %d to version %d: %w", path, stored, a.Version(), err)
	}
	return migrated, nil
}

// assess refuses what Migrate won't touch, and is done when there's nothing
// to do.
func (a App) assess(path string, stored int) (migrated Migrated, done bool, err error) {
	switch {
	case stored > a.Version():
		return Migrated{}, true, refuse(ErrNewerVersion,
			"%s is newer than this %s, which can't migrate it backwards: it is at version %d and this %s at version %d. %s",
			path, a.Name, stored, a.Name, a.Version(), a.Advice.MigrateNewer)
	case stored == a.Version():
		return Migrated{From: stored, To: stored}, true, nil
	}
	return Migrated{}, false, nil
}

// apply runs the pending scripts, checks their result and stamps the version, in
// one transaction.
func (a App) apply(db *sql.DB, stored int) error {
	want, err := a.freshFacts()
	if err != nil {
		return fmt.Errorf("reading the schema: %w", err)
	}

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, migration := range a.Migrations[stored+1:] {
		if err := runScript(conn, tx, migration.SQL); err != nil {
			return fmt.Errorf("%s: %w", migration.Name, err)
		}
	}
	if err := verify(tx, want); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO platform_schema (id, version) VALUES (1, ?)`, a.Version()); err != nil {
		return err
	}
	return tx.Commit()
}

// verify checks that the database tx is on has the structure want describes and
// no broken foreign keys.
func verify(tx *sql.Tx, want []string) error {
	got, err := facts(tx)
	if err != nil {
		return fmt.Errorf("reading the migrations' result: %w", err)
	}
	if difference := compare(want, got); len(difference) > 0 {
		return fmt.Errorf("%w (- schema.sql has it, + the result has it):\n%s",
			ErrSchemaMismatch, strings.Join(difference, "\n"))
	}
	broken, err := lines(tx, brokenForeignKeys)
	if err != nil {
		return fmt.Errorf("checking foreign keys: %w", err)
	}
	if len(broken) > 0 {
		return fmt.Errorf("%w:\n%s", ErrBrokenForeignKeys, strings.Join(broken, "\n"))
	}
	return nil
}

// Replay runs every migration, from the baseline, on an empty database and
// checks the result against Schema as Migrate does, returning
// ErrSchemaMismatch with the difference when they differ. It is how a schema
// change without its migration is caught before it reaches a database.
func (a App) Replay() (err error) {
	want, err := a.freshFacts()
	if err != nil {
		return fmt.Errorf("reading the schema: %w", err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, migration := range a.Migrations {
		if err := runScript(conn, tx, migration.SQL); err != nil {
			return fmt.Errorf("%s: %w", migration.Name, err)
		}
	}
	return verify(tx, want)
}

// runScript runs the script in tx, which conn holds. A COMMIT in the script would
// end tx and put what's left of the script, and any rollback, out of reach, so
// SQLite is told to deny it while the script runs.
func runScript(conn *sql.Conn, tx *sql.Tx, script string) (err error) {
	denied := false
	err = authorize(conn, func(action sqlite.AuthorizerActionCode, _, _, _, _ string) sqlite.AuthorizerReturnCode {
		if action == sqlite.AuthTransaction {
			denied = true
			return sqlite.AuthorizerDeny
		}
		return sqlite.AuthorizerOK
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, authorize(conn, nil)) }()

	switch _, err := tx.Exec(script); {
	case denied:
		return ErrScriptTransaction
	case err != nil:
		return fmt.Errorf("running the script: %w", err)
	}
	return nil
}

func authorize(conn *sql.Conn, policy sqlite.AuthorizerFn) error {
	return conn.Raw(func(driverConn any) error {
		registerer, ok := driverConn.(sqlite.AuthorizerRegisterer)
		if !ok {
			return errors.New("the SQLite driver has no authorizer")
		}
		return registerer.RegisterAuthorizer(policy)
	})
}

// freshFacts describes the schema as applied to an empty in-memory database. A
// transaction keeps it on one connection: each has its own in-memory database.
func (a App) freshFacts() (found []string, err error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(a.Schema); err != nil {
		return nil, err
	}
	return facts(tx)
}

// schemaTables lists the app's tables and views, leaving out SQLite's own.
const schemaTables = `WITH tables AS (
  SELECT * FROM pragma_table_list
  WHERE schema = 'main' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
) `

// factQueries each give one line per fact about a database's tables, columns,
// indexes, foreign keys or triggers. Two databases match when their lines do. An
// index's definition is there for what PRAGMAs don't show, like a partial index's
// WHERE.
var factQueries = []string{
	schemaTables + `SELECT format('%s %s (without rowid: %d, strict: %d)', type, name, wr, strict) FROM tables`,

	schemaTables + `SELECT format(
    'column %s.%s (position: %d, type: %s, not null: %d, default: %s, primary key: %d, hidden: %d)',
    t.name, c.name, c.cid, c.type, c."notnull", coalesce(c.dflt_value, 'none'), c.pk, c.hidden)
  FROM tables t, pragma_table_xinfo(t.name) c`,

	schemaTables + `SELECT format(
    'index %s on %s (unique: %d, origin: %s, partial: %d, definition: %s)',
    i.name, t.name, i."unique", i.origin, i.partial, coalesce(s.sql, 'none'))
  FROM tables t, pragma_index_list(t.name) i
  LEFT JOIN sqlite_schema s ON s.type = 'index' AND s.name = i.name`,

	schemaTables + `SELECT format(
    'index %s column %d (name: %s, descending: %d, collation: %s, key: %d)',
    i.name, x.seqno, coalesce(x.name, 'none'), x.desc, coalesce(x.coll, 'none'), x.key)
  FROM tables t, pragma_index_list(t.name) i, pragma_index_xinfo(i.name) x`,

	schemaTables + `SELECT format(
    'foreign key %s.%s to %s.%s (position: %d, on update: %s, on delete: %s, match: %s)',
    t.name, f."from", f."table", coalesce(f."to", 'its primary key'), f.seq, f.on_update, f.on_delete, f.match)
  FROM tables t, pragma_foreign_key_list(t.name) f`,

	`SELECT format('trigger %s on %s (definition: %s)', name, tbl_name, sql)
  FROM sqlite_schema WHERE type = 'trigger'`,
}

// layout matches, in SQL, either a quoted text or name, or a run of whitespace
// and comments.
var layout = regexp.MustCompile(`(?s)'[^']*'|"[^"]*"|\x60[^\x60]*\x60|\[[^\]]*\]|(?:\s|--[^\n]*|/\*.*?\*/)+`)

// plain writes each run of whitespace and comments in a fact as one space, so that
// line breaks and indentation don't count. Having a space or none still does: (1,2)
// and (1, 2) differ. Quoted texts and names stay as they are.
func plain(fact string) string {
	return strings.TrimSpace(layout.ReplaceAllStringFunc(fact, func(match string) string {
		if strings.ContainsRune("'\"`[", rune(match[0])) {
			return match
		}
		return " "
	}))
}

// facts describes the database tx is on, one line per fact.
func facts(tx *sql.Tx) ([]string, error) {
	var found []string
	for _, query := range factQueries {
		queried, err := lines(tx, query)
		if err != nil {
			return nil, err
		}
		for _, fact := range queried {
			found = append(found, plain(fact))
		}
	}
	return found, nil
}

// lines runs a query of one text column.
func lines(tx *sql.Tx, query string) ([]string, error) {
	rows, err := tx.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		found = append(found, line)
	}
	return found, rows.Err()
}

// compare lists the facts on one side only, in order, so that a fact that changed
// reads as its old line beside its new one.
func compare(want, got []string) []string {
	type line struct{ fact, sign string }
	var lines []line
	for _, fact := range want {
		if !slices.Contains(got, fact) {
			lines = append(lines, line{fact, "-"})
		}
	}
	for _, fact := range got {
		if !slices.Contains(want, fact) {
			lines = append(lines, line{fact, "+"})
		}
	}
	slices.SortFunc(lines, func(a, b line) int { return cmp.Compare(a.fact, b.fact) })

	difference := make([]string, len(lines))
	for i, l := range lines {
		difference[i] = l.sign + " " + l.fact
	}
	return difference
}
