// Package config reads the operator's settings from flags and ZIVA_* environment
// variables. There is no config file.
package config

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const defaultAddr = "127.0.0.1:8580"

// Config is the operator's settings.
type Config struct {
	// Addr is the address to listen on.
	Addr string
	// DB is the path to the database.
	DB string
	// Catalog is the path to the read-only Catalog file, which may be missing.
	Catalog string
	// AllowedHosts are extra host names to accept.
	AllowedHosts []string
	// Locale is the language names sort by, as a BCP 47 tag or a POSIX locale.
	// Empty means no particular language.
	Locale string
	// Version asks for the versions instead of a server. The other settings
	// aren't all resolved when it is set.
	Version bool
}

// Parse resolves each setting from its flag, then its ZIVA_* variable, then its
// default. An empty variable counts as unset. Usage goes to stderr.
func Parse(args []string, stderr io.Writer) (Config, error) {
	var cfg Config
	flags := flag.NewFlagSet("ziva", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&cfg.Addr, "addr", cmp.Or(os.Getenv("ZIVA_ADDR"), defaultAddr),
		"address to listen on (env ZIVA_ADDR)")
	flags.StringVar(&cfg.DB, "db", os.Getenv("ZIVA_DB"),
		"path to the database (env ZIVA_DB; default "+DefaultDBHelp+")")
	flags.StringVar(&cfg.Catalog, "catalog", os.Getenv("ZIVA_CATALOG"),
		"path to the read-only Catalog of products; a missing file means no Catalog (env ZIVA_CATALOG; default catalog.sqlite beside the database)")
	flags.Func("allowed-host", "extra host name to accept, repeatable (env ZIVA_ALLOWED_HOSTS, comma-separated)",
		func(host string) error {
			cfg.AllowedHosts = append(cfg.AllowedHosts, host)
			return nil
		})
	flags.StringVar(&cfg.Locale, "locale", defaultLocale(),
		"language names sort by, such as pl (env ZIVA_LOCALE; default $LC_ALL, $LC_COLLATE, then $LANG)")
	flags.BoolVar(&cfg.Version, "version", false, "print the build version and the schema version, then exit")
	if err := flags.Parse(args); err != nil {
		return Config{}, err
	}
	if cfg.Version {
		return cfg, nil
	}

	if cfg.AllowedHosts == nil {
		cfg.AllowedHosts = splitHosts(os.Getenv("ZIVA_ALLOWED_HOSTS"))
	}
	if cfg.DB == "" {
		db, err := DefaultDB()
		if err != nil {
			return Config{}, err
		}
		cfg.DB = db
	}
	if cfg.Catalog == "" {
		cfg.Catalog = filepath.Join(filepath.Dir(cfg.DB), "catalog.sqlite")
	}
	return cfg, nil
}

// defaultLocale takes the system's collation locale, in POSIX precedence.
func defaultLocale() string {
	return cmp.Or(os.Getenv("ZIVA_LOCALE"), os.Getenv("LC_ALL"), os.Getenv("LC_COLLATE"), os.Getenv("LANG"))
}

func splitHosts(list string) []string {
	return strings.FieldsFunc(list, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

// DefaultDBHelp says in a usage text what DefaultDB returns.
const DefaultDBHelp = "$XDG_DATA_HOME/ziva/ziva.db, or ~/.local/share/ziva/ziva.db"

// DefaultDB is the database when neither --db nor ZIVA_DB names one. It follows
// the XDG base directory rules on macOS too, where a relative $XDG_DATA_HOME is
// ignored.
func DefaultDB() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "ziva", "ziva.db"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding the default database: %w; set --db or ZIVA_DB", err)
	}
	return filepath.Join(home, ".local", "share", "ziva", "ziva.db"), nil
}
