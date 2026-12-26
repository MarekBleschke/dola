package cli_test

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/packages/backend/cli"
)

// asPantry makes this test binary run as an app called pantry, because signals and
// exit codes only exist in a process of their own.
const asPantry = "RUN_AS_PANTRY"

func TestMain(m *testing.M) {
	if os.Getenv(asPantry) == "" {
		os.Exit(m.Run())
	}
	cli.Main("pantry", func(ctx context.Context, args []string, stdout, stderr io.Writer) error {
		switch args[0] {
		case "help":
			return flag.ErrHelp
		case "usage":
			return fmt.Errorf("%w: no such shelf", cli.ErrUsage)
		case "fail":
			return errors.New("out of jars")
		case "wait":
			fmt.Fprintln(stdout, "waiting")
			<-ctx.Done()
			fmt.Fprintln(stdout, "stopping")
		case "stuck":
			fmt.Fprintln(stdout, "waiting")
			<-ctx.Done()
			fmt.Fprintln(stdout, "stopping")
			select {}
		}
		return nil
	})
}

func pantryProcess(arg string) *exec.Cmd {
	process := exec.Command(os.Args[0], arg)
	process.Env = append(os.Environ(), asPantry+"=1")
	return process
}

func TestExitCodes(t *testing.T) {
	for arg, want := range map[string]struct {
		code   int
		stderr string
	}{
		"succeed": {0, ""},
		"help":    {0, ""},
		"fail":    {1, "pantry: out of jars\n"},
		"usage":   {2, "pantry: wrong arguments: no such shelf\n"},
	} {
		t.Run(arg, func(t *testing.T) {
			process := pantryProcess(arg)
			var stderr strings.Builder
			process.Stderr = &stderr

			_ = process.Run()

			if code := process.ProcessState.ExitCode(); code != want.code || stderr.String() != want.stderr {
				t.Errorf("exit code = %d, stderr = %q, want %d and %q", code, stderr.String(), want.code, want.stderr)
			}
		})
	}
}

// startAndSignal runs pantry until it says it's waiting, signals it and waits until
// it says it's stopping.
func startAndSignal(t *testing.T, arg string, signal os.Signal) *exec.Cmd {
	t.Helper()
	process := pantryProcess(arg)
	stdout, err := process.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Process.Kill() })
	lines := bufio.NewScanner(stdout)
	if !lines.Scan() || lines.Text() != "waiting" {
		t.Fatalf("pantry printed %q, want waiting", lines.Text())
	}
	if err := process.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	if !lines.Scan() || lines.Text() != "stopping" {
		t.Fatalf("pantry printed %q, want stopping", lines.Text())
	}
	return process
}

func TestASignalStopsTheAppCleanly(t *testing.T) {
	for _, signal := range []os.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(signal.String(), func(t *testing.T) {
			if err := startAndSignal(t, "wait", signal).Wait(); err != nil {
				t.Errorf("pantry exited with %v, want a clean exit", err)
			}
		})
	}
}

func TestASecondSignalEndsAStuckShutdown(t *testing.T) {
	process := startAndSignal(t, "stuck", syscall.SIGINT)

	// The first signal's handler is released just after the app hears of it, so
	// signal until one gets through.
	done := make(chan error, 1)
	go func() { done <- process.Wait() }()
	for deadline := time.After(5 * time.Second); ; {
		_ = process.Process.Signal(syscall.SIGINT)
		select {
		case <-done:
			status := process.ProcessState.Sys().(syscall.WaitStatus)
			if !status.Signaled() || status.Signal() != syscall.SIGINT {
				t.Errorf("pantry ended with %v, want it interrupted", process.ProcessState)
			}
			return
		case <-deadline:
			t.Fatal("pantry is still running")
		case <-time.After(10 * time.Millisecond):
		}
	}
}
