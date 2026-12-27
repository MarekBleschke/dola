// Package command is the outermost layer: it wires the configuration and the
// modules into a running server.
package command

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	intakeapi "github.com/MarekBleschke/dola/apps/ziva/internal/intake/api"
	intakeapp "github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	intakestore "github.com/MarekBleschke/dola/apps/ziva/internal/intake/store"
	mealprepapi "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	mealprepapp "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	mealprepcatalog "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
	mealprepstore "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/config"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeystore"
	"github.com/MarekBleschke/dola/packages/backend/cli"
	"github.com/MarekBleschke/dola/packages/backend/httpserver"
)

// version is the build version. mise run build sets it with -ldflags.
var version = "dev"

// NewServer wires every module onto one server, whose single-page app is the
// built UI in frontend. Foods are copied out of catalog; nil means no Catalog.
// Names sort by compare. db and compare may be nil for a server that only
// describes its API, which never reaches either.
func NewServer(frontend fs.FS, db *sql.DB, catalog *mealprepcatalog.Catalog, compare func(a, b string) int, allowedHosts ...string) *httpserver.Server {
	if catalog == nil {
		catalog = mealprepcatalog.Open("")
	}
	server := httpserver.New(httpserver.Options{
		App:          "ziva",
		Version:      version,
		APICache:     httpserver.Revalidate,
		Frontend:     frontend,
		AllowedHosts: allowedHosts,
	})
	keys := requestkeys.New(requestkeystore.New(db), time.Now)
	mealTypes := mealprepstore.NewMealTypes(db)
	transactions := mealprepstore.NewTransactions(db)
	plans := mealprepapp.NewPlans(mealprepstore.NewPlans(db), mealTypes, transactions, keys, compare, time.Now)
	foods := mealprepapp.NewFoods(mealprepstore.NewFoods(db), catalog, keys, compare)
	recipes := mealprepapp.NewRecipes(mealprepstore.NewRecipes(db), foods, mealprepstore.NewIngredientLinks(db), transactions, keys, compare)
	lists := mealprepapp.NewGroceryLists(mealprepstore.NewGroceryLists(db), plans, recipes, time.Now)
	mealprepapi.RegisterGroceryLists(server.API, lists)
	mealprepapi.Register(server.API, mealprepapp.NewMealTypes(mealTypes), recipes, plans)
	mealprepapi.RegisterFoods(server.API, foods)
	mealprepapi.RegisterVariantGroups(server.API, mealprepapp.NewVariantGroups(mealprepstore.NewVariantGroups(db), compare))
	mealprepapi.RegisterRecipeBooks(server.API, mealprepapp.NewRecipeBooks(mealprepstore.NewRecipeBooks(db), compare))
	intakeGoals := intakestore.NewGoals(db)
	intakeDays := intakeapp.NewDays(intakestore.NewMealTypes(db), intakestore.NewEntries(db), intakeGoals, intakestore.NewFoods(db), intakeFoods{foods, transactions}, intakeRecipes{recipes}, keys)
	intakeapi.Register(server.API, intakeDays, intakeapp.NewGoals(intakeGoals))
	intakeapi.RegisterPlanCopies(server.API, intakeapp.NewPlanCopies(intakeDays, intakePlans{plans, intakeRecipes{recipes}}))
	return server
}

// Run starts ziva and blocks until the server fails, or until ctx is cancelled
// and the requests in flight have finished.
//
// `ziva migrate` instead brings the database up to this binary's version and
// returns. Wrong arguments to it return cli.ErrUsage.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, frontend fs.FS) error {
	if len(args) > 0 && args[0] == "migrate" {
		return cli.Migrate(cli.Migration{
			App:           "ziva",
			Migrate:       database.Migrate,
			DefaultDB:     config.DefaultDB,
			DefaultDBHelp: config.DefaultDBHelp,
		}, args[1:], stdout, stderr)
	}
	cfg, err := config.Parse(args, stderr)
	if err != nil {
		return err
	}
	if cfg.Version {
		_, err := fmt.Fprintf(stdout, "ziva %s\nschema %d\n", version, database.Version())
		return err
	}

	// Building this first means a bad --locale fails at startup, not on the first
	// request.
	compare, err := collation.New(cfg.Locale)
	if err != nil {
		return err
	}

	catalog := mealprepcatalog.Open(cfg.Catalog)
	defer catalog.Close()

	return cli.Serve(ctx, cli.Service{
		App:    "ziva",
		Addr:   cfg.Addr,
		DB:     cfg.DB,
		OpenDB: database.Open,
		Handler: func(db *sql.DB, log *slog.Logger) http.Handler {
			logFiles(log, cfg)
			return NewServer(frontend, db, catalog, compare, cfg.AllowedHosts...)
		},
		AllowedHostsHint: "--allowed-host",
		Stderr:           stderr,
	})
}

// logFiles logs what ziva found about the files it was given.
func logFiles(log *slog.Logger, cfg config.Config) {
	if config.InSyncedFolder(cfg.DB) {
		log.Warn("the database is in a synced folder, which can corrupt it: move it somewhere that isn't synced",
			"db", cfg.DB)
	}
	if _, err := os.Stat(cfg.Catalog); err != nil {
		log.Info("no Catalog: food search covers only your foods", "catalog", cfg.Catalog)
	} else {
		log.Info("food search includes the Catalog", "catalog", cfg.Catalog)
	}
}
