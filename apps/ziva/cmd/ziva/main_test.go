package main_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

const versionVar = "github.com/MarekBleschke/dola/apps/ziva/internal/command.version"

// build compiles the real binary, because signals, exit codes and the injected
// version only exist there. It builds without cgo, as ziva must.
func build(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "ziva")
	ldflags := fmt.Sprintf("-X %s=1.2.3-test", versionVar)
	compile := exec.Command("go", "build", "-ldflags", ldflags, "-o", binary, ".")
	compile.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("building ziva: %v\n%s", err, out)
	}
	return binary
}

func TestVersionPrintsTheInjectedBuildVersionAndTheSchemaVersion(t *testing.T) {
	out, err := exec.Command(build(t), "--version").Output()

	if err != nil {
		t.Fatalf("ziva --version: %v", err)
	}
	if got, want := string(out), fmt.Sprintf("ziva 1.2.3-test\nschema %d\n", database.Version()); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestMigrateExitCodes(t *testing.T) {
	binary := build(t)
	current := filepath.Join(t.TempDir(), "ziva.db")
	db, _, err := database.Open(current)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"a current database", []string{"--db", current}, 0},
		{"a missing database", []string{"--db", filepath.Join(t.TempDir(), "missing.db")}, 1},
		{"a script as an argument", []string{"--db", current, "0001-lists.sql"}, 2},
		{"an unknown flag", []string{"--nope"}, 2},
		{"asking for help", []string{"-h"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			process := exec.Command(binary, append([]string{"migrate"}, tt.args...)...)
			process.Env = append(os.Environ(), "ZIVA_DB=")

			out, err := process.CombinedOutput()

			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != tt.want {
				t.Errorf("exit code = %d, want %d\n%s", code, tt.want, out)
			}
		})
	}
}

func TestARefusedFileExitsNonZeroAndNamesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("shopping list\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := build(t)
	// A ziva that doesn't refuse would serve until killed.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, binary, "--addr", "127.0.0.1:0", "--db", path).CombinedOutput()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("ziva returned %v, want exit status 1\n%s", err, out)
	}
	if !strings.Contains(string(out), path) {
		t.Errorf("output does not name %s:\n%s", path, out)
	}
}

func TestSignalsStopZivaCleanly(t *testing.T) {
	binary := build(t)
	for name, signal := range map[string]os.Signal{"SIGINT": syscall.SIGINT, "SIGTERM": syscall.SIGTERM} {
		t.Run(name, func(t *testing.T) {
			process := exec.Command(binary, "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "ziva.db"))
			stderr, err := process.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := process.Start(); err != nil {
				t.Fatal(err)
			}
			defer process.Process.Kill()

			log := make(chan string)
			go func() {
				defer close(log)
				for lines := bufio.NewScanner(stderr); lines.Scan(); {
					log <- lines.Text()
				}
			}()
			waitForLine(t, log, "ziva is running")

			if err := process.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}

			waitForLine(t, log, "ziva stopped")
			for range log {
			}
			if err := process.Wait(); err != nil {
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					t.Fatalf("ziva exited with %v, want a clean exit", exit)
				}
				t.Fatal(err)
			}
		})
	}
}

func waitForLine(t *testing.T, log <-chan string, text string) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case line, open := <-log:
			if !open {
				t.Fatalf("log ended before %q", text)
			}
			if strings.Contains(line, text) {
				return
			}
		case <-timeout:
			t.Fatalf("timed out waiting for %q", text)
		}
	}
}
