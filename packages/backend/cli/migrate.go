package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/MarekBleschke/dola/packages/database"
)

// Migration is what an app's migrate command needs to know about the app.
type Migration struct {
	// App is the app's name. The command takes the database from <APP>_DB when
	// --db doesn't name it.
	App string
	// Migrate brings the database at path up to this build's version.
	Migrate func(path string) (database.Migrated, error)
	// DefaultDB finds the database when neither --db nor <APP>_DB names it.
	DefaultDB func() (string, error)
	// DefaultDBHelp says in the usage which database that is.
	DefaultDBHelp string
}

// migrated is the line `<app> migrate --json` prints. packages/update reads it for
// the preview and update tools, so its keys only grow.
type migrated struct {
	DB   string `json:"db"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

// Migrate is an app's migrate command: it brings the database up to this build's
// version with the embedded migrations and says which versions it moved between.
// Wrong arguments return ErrUsage, and -h flag.ErrHelp.
func Migrate(m Migration, args []string, stdout, stderr io.Writer) error {
	env := strings.ToUpper(m.App) + "_DB"
	flags := flag.NewFlagSet(m.App+" migrate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(stderr, "usage: %[1]s migrate [--db <path>] [--json]\n\n"+
			"Brings the database up to this %[1]s's schema version with its embedded migrations.\n"+
			"It takes no backup: back the database up first.\n", m.App)
		flags.PrintDefaults()
	}
	db := flags.String("db", os.Getenv(env),
		fmt.Sprintf("path to the database (env %s; default %s)", env, m.DefaultDBHelp))
	asJSON := flags.Bool("json", false, `print one JSON line {"db", "from", "to"} instead of a sentence`)
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return err
	case err != nil:
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}
	if flags.NArg() > 0 {
		flags.Usage()
		return fmt.Errorf("%w: %s migrate takes no arguments, only --db and --json", ErrUsage, m.App)
	}

	path := *db
	if path == "" {
		var err error
		if path, err = m.DefaultDB(); err != nil {
			return err
		}
	}
	result, err := m.Migrate(path)
	switch {
	case err != nil:
		return err
	case *asJSON:
		return json.NewEncoder(stdout).Encode(migrated{path, result.From, result.To})
	case result.Current():
		_, err = fmt.Fprintf(stdout, "%s is already at version %d, so there's nothing to migrate\n", path, result.To)
	default:
		_, err = fmt.Fprintf(stdout, "migrated %s from version %d to version %d\n", path, result.From, result.To)
	}
	return err
}
