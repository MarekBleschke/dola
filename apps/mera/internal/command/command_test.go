package command_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/command"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
	"github.com/MarekBleschke/dola/packages/backend/cli"
	shared "github.com/MarekBleschke/dola/packages/database"
)

// freshDatabase is a database Mera made, closed, and then changed.
func freshDatabase(t *testing.T, changes ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mera.db")
	db, _, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range changes {
		if _, err := db.Exec(change); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// clearEnv keeps a developer's own settings out of a test.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"MERA_DB", "MERA_ALLOWED_HOSTS"} {
		t.Setenv(name, "")
	}
	t.Setenv("MERA_ADDR", "127.0.0.1:0")
}

func runMera(t *testing.T, args ...string) (stdout string, err error) {
	t.Helper()
	var out bytes.Buffer
	// A start that should have been refused ends here instead of serving forever.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err = command.Run(ctx, args, &out, io.Discard, fstest.MapFS{})
	return out.String(), err
}

func TestVersionPrintsTheBuildAndTheSchemaWithoutADatabase(t *testing.T) {
	clearEnv(t)
	path := filepath.Join(t.TempDir(), "mera.db")
	t.Setenv("MERA_DB", path)

	stdout, err := runMera(t, "--version")

	if want := fmt.Sprintf("mera dev\nschema %d\n", database.Version()); err != nil || stdout != want {
		t.Errorf("--version printed %q, %v, want %q", stdout, err, want)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a database appeared: %v", err)
	}
}

func TestMigrateReportsACurrentDatabaseAndLeavesItAlone(t *testing.T) {
	clearEnv(t)
	path := freshDatabase(t)
	before := content(t, path)

	stdout, err := runMera(t, "migrate", "--db", path)

	if want := fmt.Sprintf("%s is already at version %d", path, database.Version()); err != nil || !strings.Contains(stdout, want) {
		t.Errorf("migrate printed %q, %v, want %q", stdout, err, want)
	}
	if content(t, path) != before {
		t.Error("the database changed")
	}
}

// packages/update reads this line, so its keys are a contract.
func TestMigrateJSONReportsTheVersionsOnOneLine(t *testing.T) {
	clearEnv(t)
	path := freshDatabase(t)

	stdout, err := runMera(t, "migrate", "--json", "--db", path)

	if want := fmt.Sprintf(`{"db":%q,"from":%d,"to":%[2]d}`+"\n", path, database.Version()); err != nil || stdout != want {
		t.Errorf("migrate --json printed %q, %v, want %q", stdout, err, want)
	}
}

func TestMigrateTakesTheDatabaseFromTheEnvironmentThenTheUsualPath(t *testing.T) {
	clearEnv(t)
	t.Chdir(t.TempDir())

	_, err := runMera(t, "migrate")
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), filepath.Join("data", "mera.db")) {
		t.Errorf("migrate returned %v, want data/mera.db missing", err)
	}
	if _, err := os.Stat("data"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("migrate created the folder: %v", err)
	}

	path := freshDatabase(t)
	t.Setenv("MERA_DB", path)
	if stdout, err := runMera(t, "migrate"); err != nil || !strings.Contains(stdout, path) {
		t.Errorf("migrate printed %q, %v, want it to use %s", stdout, err, path)
	}
}

func TestMigrateRefusesWhatItCannotMigrate(t *testing.T) {
	for name, tt := range map[string]struct {
		change string
		want   error
		advice string
	}{
		"newer":       {`UPDATE platform_schema SET version = version + 1`, shared.ErrNewerVersion, "mera/backups/"},
		"unversioned": {`DROP TABLE platform_schema`, shared.ErrNotAppDatabase, "before numbered migrations"},
	} {
		t.Run(name, func(t *testing.T) {
			clearEnv(t)
			path := freshDatabase(t, tt.change)
			before := content(t, path)

			_, err := runMera(t, "migrate", "--db", path)

			if !errors.Is(err, tt.want) || !strings.Contains(err.Error(), tt.advice) {
				t.Errorf("migrate returned %v, want %v saying %q", err, tt.want, tt.advice)
			}
			if content(t, path) != before {
				t.Error("the database changed")
			}
		})
	}
}

func TestWrongArgumentsAreAUsageError(t *testing.T) {
	for name, args := range map[string][]string{
		"an unknown command":      {"serve"},
		"an unknown flag":         {"--nope"},
		"migrate, unknown flag":   {"migrate", "--nope"},
		"migrate, extra argument": {"migrate", "--db", "mera.db", "0001-step.sql"},
	} {
		t.Run(name, func(t *testing.T) {
			clearEnv(t)
			t.Chdir(t.TempDir())

			if _, err := runMera(t, args...); !errors.Is(err, cli.ErrUsage) {
				t.Errorf("run returned %v, want %v", err, cli.ErrUsage)
			}
		})
	}
}

func TestADatabaseAtAnotherVersionStopsTheStart(t *testing.T) {
	for name, tt := range map[string]struct {
		change string
		want   error
	}{
		"older":       {`UPDATE platform_schema SET version = version - 1`, shared.ErrDifferentVersion},
		"newer":       {`UPDATE platform_schema SET version = version + 1`, shared.ErrDifferentVersion},
		"unversioned": {`DROP TABLE platform_schema`, shared.ErrNotAppDatabase},
	} {
		t.Run(name, func(t *testing.T) {
			clearEnv(t)
			path := freshDatabase(t, tt.change)
			t.Setenv("MERA_DB", path)
			before := content(t, path)

			if _, err := runMera(t); !errors.Is(err, tt.want) {
				t.Errorf("run returned %v, want %v", err, tt.want)
			}
			if content(t, path) != before {
				t.Error("the database changed")
			}
		})
	}
}

// syncBuffer is a log that one goroutine writes while the test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// container:update refuses to back up a database with a -wal file beside it.
func TestPlainMeraServesAndFoldsTheWALBackWhenStopped(t *testing.T) {
	clearEnv(t)
	path := filepath.Join(t.TempDir(), "data", "mera.db")
	t.Setenv("MERA_DB", path)
	t.Setenv("MERA_ALLOWED_HOSTS", "other.example mera.example")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var log syncBuffer
	done := make(chan error, 1)
	go func() { done <- command.Run(ctx, nil, io.Discard, &log, fstest.MapFS{}) }()

	url := regexp.MustCompile(`url=(\S+)`)
	var found []string
	for deadline := time.Now().Add(5 * time.Second); found == nil; found = url.FindStringSubmatch(log.String()) {
		if time.Now().After(deadline) {
			t.Fatalf("mera did not start: %s", log.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	request, err := http.NewRequest(http.MethodGet, found[1]+"/api/months/2026-02/budget", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "mera.example"
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var month struct{ Month string }
	if err := json.NewDecoder(response.Body).Decode(&month); err != nil || month.Month != "2026-02" {
		t.Errorf("month = %+v, %v", month, err)
	}
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Errorf("no WAL while Mera runs: %v", err)
	}

	stop()
	if err := <-done; err != nil {
		t.Fatalf("run returned %v, want a clean stop", err)
	}
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Errorf("files after stopping = %v, %v, want only the database", files, err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var entry string
	if err := db.QueryRow(`SELECT id FROM ledger_budget_entries`).Scan(&entry); err != nil || entry != "monthly-amount" {
		t.Errorf("entry = %q, %v", entry, err)
	}
}
