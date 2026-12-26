package database

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
)

// Migration is one numbered script.
type Migration struct {
	// Number is the version a database is at once the script has run.
	Number int
	// Name is the script's file name, NNNN-<slug>.sql.
	Name string
	// SQL is the script.
	SQL string
}

// Migrations are scripts numbered from 0, the baseline, with no gaps, in order.
// The last number is the version they bring a database to.
type Migrations []Migration

// Version is the number of the last script.
func (m Migrations) Version() int {
	return m[len(m)-1].Number
}

// scriptName is a migration's file name: four digits, a dash, a slug.
var scriptName = regexp.MustCompile(`^(\d{4})-[a-z0-9]+(-[a-z0-9]+)*\.sql$`)

// ParseMigrations reads the .sql files at the top of fsys as migrations. It
// refuses a set that doesn't start at 0000, skips or repeats a number, or holds
// a file named otherwise.
func ParseMigrations(fsys fs.FS) (Migrations, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	var set Migrations
	for _, name := range names {
		match := scriptName.FindStringSubmatch(name)
		if match == nil {
			return nil, fmt.Errorf("migration %s: name it NNNN-<slug>.sql, in lowercase", name)
		}
		number, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, fmt.Errorf("migration %s: %w", name, err)
		}
		if number != len(set) {
			return nil, fmt.Errorf("migration %s: expected number %04d next, so numbers start at 0000 and none is skipped or repeated", name, len(set))
		}
		script, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		set = append(set, Migration{Number: number, Name: name, SQL: string(script)})
	}
	if len(set) == 0 {
		return nil, errors.New("no migrations: there must be at least 0000, the baseline")
	}
	return set, nil
}

// MustParseMigrations is ParseMigrations for scripts embedded in the binary. A
// broken set is a build mistake that any test of the app catches, so it panics.
func MustParseMigrations(fsys fs.FS) Migrations {
	set, err := ParseMigrations(fsys)
	if err != nil {
		panic(err)
	}
	return set
}
