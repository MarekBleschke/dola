// Package command is the outermost layer: it wires the settings and the database into
// a running server.
package command

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // so that Poland's time is known wherever Mera runs

	ledgerapi "github.com/MarekBleschke/dola/apps/mera/internal/ledger/api"
	ledgerapp "github.com/MarekBleschke/dola/apps/mera/internal/ledger/app"
	ledgerstore "github.com/MarekBleschke/dola/apps/mera/internal/ledger/store"
	plansapi "github.com/MarekBleschke/dola/apps/mera/internal/plans/api"
	plansapp "github.com/MarekBleschke/dola/apps/mera/internal/plans/app"
	plansstore "github.com/MarekBleschke/dola/apps/mera/internal/plans/store"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
	"github.com/MarekBleschke/dola/packages/backend/cli"
	"github.com/MarekBleschke/dola/packages/backend/httpserver"
)

// version is the build version. mise run build sets it with -ldflags.
var version = "dev"

const (
	defaultAddr = "127.0.0.1:8581"
	defaultDB   = "data/mera.db"
)

const usage = `usage: mera [--version]
       mera migrate [--db <path>] [--json]

Serves the API and the PWA on MERA_ADDR (default ` + defaultAddr + `) with the
database at MERA_DB (default ` + defaultDB + `).

  --version   print the build version and the schema version, then exit
  migrate     bring a database up to this build's schema version
`

// poland is where the owner's days begin and end. The container runs in UTC.
var poland = func() *time.Location {
	location, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		panic(err) // The data is a part of the binary.
	}
	return location
}()

// NewServer puts Mera's API and the built UI in frontend on one server. frontend and
// db may be nil for a server that answers no page and no operation that reads data. The
// plans are worked out for the month now is in, and a contribution gets its day from now,
// both by the date in Poland.
func NewServer(frontend fs.FS, db *sql.DB, now func() time.Time, allowedHosts ...string) *httpserver.Server {
	server := httpserver.New(httpserver.Options{
		App:          "Mera",
		Version:      version,
		APICache:     httpserver.NoStore,
		Frontend:     frontend,
		AllowedHosts: allowedHosts,
	})
	today := func() time.Time { return now().In(poland) }
	receipts := saves.NewReceipts(db)
	transactions := database.NewTransactions(db)
	ledger := ledgerstore.New(db)
	bills := plansapp.NewBills(plansstore.NewBills(db), transactions, today)
	budget := ledgerapp.NewBudget(ledger, transactions, bills, today)
	salda := ledgerapp.NewSalda(ledger, transactions)
	ledgerapi.Register(server.API, receipts, budget, salda, ledgerapp.NewMonths(ledger, transactions, budget, salda))
	plansapi.Register(server.API, receipts,
		plansapp.NewFWN(plansstore.NewFWN(db), transactions),
		bills)
	saves.Register(server.API, receipts)
	return server
}

// Run serves Mera until ctx is cancelled and the requests in flight have finished, or
// does what args ask for instead and returns. Wrong arguments return cli.ErrUsage.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, frontend fs.FS) error {
	if len(args) > 0 && args[0] == "migrate" {
		return cli.Migrate(cli.Migration{
			App:           "mera",
			Migrate:       database.Migrate,
			DefaultDB:     func() (string, error) { return defaultDB, nil },
			DefaultDBHelp: defaultDB,
		}, args[1:], stdout, stderr)
	}
	printVersion, err := parse(args, stderr)
	if err != nil {
		return err
	}
	if printVersion {
		_, err := fmt.Fprintf(stdout, "mera %s\nschema %d\n", version, database.Version())
		return err
	}
	return cli.Serve(ctx, cli.Service{
		App:    "mera",
		Addr:   cmp.Or(os.Getenv("MERA_ADDR"), defaultAddr),
		DB:     cmp.Or(os.Getenv("MERA_DB"), defaultDB),
		OpenDB: database.Open,
		Handler: func(db *sql.DB, _ *slog.Logger) http.Handler {
			return NewServer(frontend, db, time.Now, strings.Fields(os.Getenv("MERA_ALLOWED_HOSTS"))...)
		},
		AllowedHostsHint: "MERA_ALLOWED_HOSTS",
		Stderr:           stderr,
	})
}

// parse reads the arguments of plain mera, which takes only --version.
func parse(args []string, stderr io.Writer) (printVersion bool, err error) {
	flags := flag.NewFlagSet("mera", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	flags.BoolVar(&printVersion, "version", false, "")
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return false, err
	case err != nil:
		return false, fmt.Errorf("%w: %w", cli.ErrUsage, err)
	}
	if flags.NArg() > 0 {
		flags.Usage()
		return false, fmt.Errorf("%w: unexpected %q", cli.ErrUsage, flags.Arg(0))
	}
	return printVersion, nil
}
