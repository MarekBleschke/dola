package config_test

import (
	"io"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/config"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"ZIVA_ADDR", "ZIVA_DB", "ZIVA_CATALOG", "ZIVA_ALLOWED_HOSTS", "ZIVA_LOCALE", "LC_ALL", "LC_COLLATE", "LANG", "XDG_DATA_HOME"} {
		t.Setenv(name, "")
	}
}

func parse(t *testing.T, args ...string) config.Config {
	t.Helper()
	cfg, err := config.Parse(args, io.Discard)
	if err != nil {
		t.Fatalf("Parse(%q) returned %v", args, err)
	}
	return cfg
}

func TestParseDefaults(t *testing.T) {
	clearEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	cfg := parse(t)

	if want := "127.0.0.1:8580"; cfg.Addr != want {
		t.Errorf("Addr = %q, want %q", cfg.Addr, want)
	}
	if want := filepath.Join(home, ".local/share/ziva/ziva.db"); cfg.DB != want {
		t.Errorf("DB = %q, want %q", cfg.DB, want)
	}
	if len(cfg.AllowedHosts) != 0 {
		t.Errorf("AllowedHosts = %q, want none", cfg.AllowedHosts)
	}
}

func TestParseTakesEnvOverDefaults(t *testing.T) {
	clearEnv(t)
	t.Setenv("ZIVA_ADDR", "127.0.0.1:1")
	t.Setenv("ZIVA_DB", "/from/env.db")
	t.Setenv("ZIVA_ALLOWED_HOSTS", "pantry.lan, kitchen.lan,")

	cfg := parse(t)

	if cfg.Addr != "127.0.0.1:1" || cfg.DB != "/from/env.db" {
		t.Errorf("cfg = %+v, want the env values", cfg)
	}
	if want := []string{"pantry.lan", "kitchen.lan"}; !slices.Equal(cfg.AllowedHosts, want) {
		t.Errorf("AllowedHosts = %q, want %q", cfg.AllowedHosts, want)
	}
}

func TestParseTakesFlagsOverEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("ZIVA_ADDR", "127.0.0.1:1")
	t.Setenv("ZIVA_DB", "/from/env.db")
	t.Setenv("ZIVA_ALLOWED_HOSTS", "pantry.lan")

	cfg := parse(t, "--addr", "127.0.0.1:2", "--db", "/from/flag.db", "--allowed-host", "kitchen.lan", "--allowed-host", "cellar.lan")

	if cfg.Addr != "127.0.0.1:2" || cfg.DB != "/from/flag.db" {
		t.Errorf("cfg = %+v, want the flag values", cfg)
	}
	if want := []string{"kitchen.lan", "cellar.lan"}; !slices.Equal(cfg.AllowedHosts, want) {
		t.Errorf("AllowedHosts = %q, want %q", cfg.AllowedHosts, want)
	}
}

func TestTheCatalogDefaultsToTheDatabasesDirectory(t *testing.T) {
	clearEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	if got, want := parse(t).Catalog, filepath.Join(home, ".local/share/ziva/catalog.sqlite"); got != want {
		t.Errorf("Catalog = %q, want %q", got, want)
	}
	if got := parse(t, "--db", "/data/ziva.db").Catalog; got != "/data/catalog.sqlite" {
		t.Errorf("Catalog beside --db = %q, want /data/catalog.sqlite", got)
	}
}

func TestTheCatalogPathComesFromEnvThenFlag(t *testing.T) {
	clearEnv(t)
	t.Setenv("ZIVA_DB", "/data/ziva.db")
	t.Setenv("ZIVA_CATALOG", "/env/catalog.sqlite")

	if got := parse(t).Catalog; got != "/env/catalog.sqlite" {
		t.Errorf("Catalog = %q, want the env value", got)
	}
	if got := parse(t, "--catalog", "/flag/catalog.sqlite").Catalog; got != "/flag/catalog.sqlite" {
		t.Errorf("Catalog = %q, want the flag value", got)
	}
}

func TestParseVersionNeedsNoHomeDirectory(t *testing.T) {
	clearEnv(t)
	t.Setenv("HOME", "")

	if cfg := parse(t, "--version"); !cfg.Version {
		t.Errorf("cfg = %+v, want Version set", cfg)
	}
}

func TestParseRejectsUnknownFlags(t *testing.T) {
	if _, err := config.Parse([]string{"--nope"}, io.Discard); err == nil {
		t.Error("Parse returned nil, want an error")
	}
}

func TestInSyncedFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	tests := []struct {
		db   string
		want bool
	}{
		{db: "Library/Mobile Documents/com~apple~CloudDocs/ziva.db", want: true},
		{db: "Library/CloudStorage/Box-Box/deep/down/ziva.db", want: true},
		{db: "Dropbox/ziva.db", want: true},
		{db: "Google Drive/ziva.db", want: true},
		{db: "OneDrive/ziva.db", want: true},
		{db: ".local/share/ziva/ziva.db"},
		{db: "DropboxBackup/ziva.db"},
		{db: "Dropbox/../ziva.db"},
	}
	for _, tt := range tests {
		t.Run(tt.db, func(t *testing.T) {
			if got := config.InSyncedFolder(home + "/" + tt.db); got != tt.want {
				t.Errorf("InSyncedFolder = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseLocalePrecedence(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		args []string
		want string
	}{
		{name: "nothing set", want: ""},
		{name: "LANG", env: map[string]string{"LANG": "de_DE.UTF-8"}, want: "de_DE.UTF-8"},
		{name: "LC_COLLATE beats LANG", env: map[string]string{"LANG": "de_DE", "LC_COLLATE": "fr_FR"}, want: "fr_FR"},
		{name: "LC_ALL beats LC_COLLATE", env: map[string]string{"LC_COLLATE": "fr_FR", "LC_ALL": "pl_PL"}, want: "pl_PL"},
		{name: "ZIVA_LOCALE beats LC_ALL", env: map[string]string{"LC_ALL": "pl_PL", "ZIVA_LOCALE": "en"}, want: "en"},
		{name: "flag beats ZIVA_LOCALE", env: map[string]string{"ZIVA_LOCALE": "en"}, args: []string{"--locale", "pl"}, want: "pl"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			for name, value := range tt.env {
				t.Setenv(name, value)
			}
			if got := parse(t, tt.args...).Locale; got != tt.want {
				t.Errorf("Locale = %q, want %q", got, tt.want)
			}
		})
	}
}
