package testsupport

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Result is what one run of the built CLI left behind.
type Result struct {
	Args           []string
	Stdout, Stderr string
	ExitCode       int
}

// Problem is the JSON error a failed command writes to standard error.
type Problem struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Fix     string         `json:"fix"`
	Status  int            `json:"status"`
	Details map[string]any `json:"details"`
	Errors  []struct {
		Location string `json:"location"`
		Message  string `json:"message"`
	} `json:"errors"`
}

// Run runs the built CLI against a server, as an agent would, with nothing on
// standard input.
func Run(t *testing.T, baseURL string, args ...string) Result {
	t.Helper()
	return RunWithInput(t, baseURL, nil, args...)
}

// RunJSON runs the built CLI with a text, normally JSON, on standard input.
func RunJSON(t *testing.T, baseURL, input string, args ...string) Result {
	t.Helper()
	return RunWithInput(t, baseURL, strings.NewReader(input), args...)
}

// RunWithInput runs the built CLI with any reader as standard input.
func RunWithInput(t *testing.T, baseURL string, stdin io.Reader, args ...string) Result {
	t.Helper()
	return run(t, baseURL, stdin, func(*os.Process) {}, args...)
}

// RunAndSignal runs the built CLI and sends it a signal once ready returns.
func RunAndSignal(t *testing.T, baseURL string, signal os.Signal, ready func(), args ...string) Result {
	t.Helper()
	return run(t, baseURL, nil, func(process *os.Process) {
		ready()
		if err := process.Signal(signal); err != nil {
			t.Errorf("sending %s: %v", signal, err)
		}
	}, args...)
}

func run(t *testing.T, baseURL string, stdin io.Reader, started func(*os.Process), args ...string) Result {
	t.Helper()
	command := exec.Command(built(t).cli, args...)
	command.Env = append(os.Environ(), "ZIVA_BASE_URL="+baseURL)
	command.Stdin = stdin
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Start()
	if err == nil {
		started(command.Process)
		err = command.Wait()
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("running ziva-cli %s: %v", strings.Join(args, " "), err)
	}
	return Result{Args: args, Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: command.ProcessState.ExitCode()}
}

// Decode requires success, with JSON on standard output and nothing on standard
// error, and decodes the result into target.
func (r Result) Decode(t *testing.T, target any) {
	t.Helper()
	if r.ExitCode != 0 || r.Stderr != "" {
		t.Fatalf("ziva-cli %s exited %d, want success\nstdout: %s\nstderr: %s", strings.Join(r.Args, " "), r.ExitCode, r.Stdout, r.Stderr)
	}
	if err := json.Unmarshal([]byte(r.Stdout), target); err != nil {
		t.Fatalf("decoding the result of ziva-cli %s: %v\n%s", strings.Join(r.Args, " "), err, r.Stdout)
	}
}

// Object is Decode for a result that is one JSON object.
func (r Result) Object(t *testing.T) map[string]any {
	t.Helper()
	var object map[string]any
	r.Decode(t, &object)
	return object
}

// Fails requires the exit code and error code, nothing on standard output, and
// exactly one JSON error with a message and a fix on standard error.
func (r Result) Fails(t *testing.T, exitCode int, code string) Problem {
	t.Helper()
	var problem Problem
	if err := json.Unmarshal([]byte(r.Stderr), &problem); err != nil {
		t.Fatalf("ziva-cli %s exited %d without one JSON error: %v\nstdout: %s\nstderr: %s", strings.Join(r.Args, " "), r.ExitCode, err, r.Stdout, r.Stderr)
	}
	if r.ExitCode != exitCode || problem.Code != code {
		t.Errorf("ziva-cli %s exited %d with %q, want %d with %q\nstderr: %s", strings.Join(r.Args, " "), r.ExitCode, problem.Code, exitCode, code, r.Stderr)
	}
	if r.Stdout != "" {
		t.Errorf("ziva-cli %s failed but wrote to standard output: %s", strings.Join(r.Args, " "), r.Stdout)
	}
	if problem.Message == "" || problem.Fix == "" {
		t.Errorf("ziva-cli %s: error lacks a message or a fix: %s", strings.Join(r.Args, " "), r.Stderr)
	}
	return problem
}
