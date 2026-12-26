package command_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/command"
	shared "github.com/MarekBleschke/dola/packages/database"
)

func TestTheFirstStartLogsTheNewDatabase(t *testing.T) {
	clearConfigEnv(t)
	path := filepath.Join(t.TempDir(), "data", "ziva.db")
	want := "created new database at " + path

	first := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0", "--db", path)

	if !strings.Contains(first.log.String(), want) {
		t.Errorf("log does not contain %q:\n%s", want, first.log)
	}
	if err := first.stop(); err != nil {
		t.Fatalf("Run returned %v, want nil", err)
	}

	second := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0", "--db", path)

	if strings.Contains(second.log.String(), want) {
		t.Errorf("a later start logged a new database:\n%s", second.log)
	}
}

func TestStoppingFoldsTheWALBack(t *testing.T) {
	clearConfigEnv(t)
	path := filepath.Join(t.TempDir(), "ziva.db")
	running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0", "--db", path)
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatalf("no WAL while ziva runs: %v", err)
	}

	if err := running.stop(); err != nil {
		t.Fatalf("Run returned %v, want nil", err)
	}

	if _, err := os.Stat(path + "-wal"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("WAL after stopping: %v, want it gone", err)
	}
}

func TestAFileThatIsNotZivasStopsTheStart(t *testing.T) {
	clearConfigEnv(t)
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("shopping list\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := command.Run(t.Context(), []string{"--addr", "127.0.0.1:0", "--db", path}, io.Discard, io.Discard, fstest.MapFS{})

	if !errors.Is(err, shared.ErrNotAppDatabase) {
		t.Errorf("Run returned %v, want %v", err, shared.ErrNotAppDatabase)
	}
}
