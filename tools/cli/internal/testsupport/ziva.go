// Package testsupport starts disposable real Ziva servers for CLI integration
// tests. It seeds and reads them only through Ziva's HTTP API.
package testsupport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type Ziva struct {
	BaseURL string
	client  *http.Client
}

type Recipe struct {
	ID       int64 `json:"id"`
	Revision int64 `json:"revision"`
}

// binaries are the two programs the tests run. Every test uses the same ones, as
// building them takes longer than the tests themselves.
type binaries struct {
	ziva, cli string
	err       error
}

// buildFolder holds the binaries, once a test has asked for them.
var buildFolder string

var buildOnce = sync.OnceValue(func() binaries {
	folder, err := os.MkdirTemp("", "ziva-cli-test-")
	if err != nil {
		return binaries{err: err}
	}
	buildFolder = folder
	result := binaries{ziva: filepath.Join(folder, "ziva"), cli: filepath.Join(folder, "ziva-cli")}
	for _, program := range []struct{ module, command, binary string }{
		{filepath.Join("apps", "ziva"), "./cmd/ziva", result.ziva},
		{filepath.Join("tools", "cli"), "./cmd/ziva-cli", result.cli},
	} {
		build := exec.Command("go", "build", "-o", program.binary, program.command)
		build.Dir = filepath.Join(repositoryRoot(), program.module)
		if output, err := build.CombinedOutput(); err != nil {
			result.err = fmt.Errorf("building %s: %w\n%s", program.command, err, output)
			break
		}
	}
	return result
})

func built(t *testing.T) binaries {
	t.Helper()
	result := buildOnce()
	if result.err != nil {
		t.Fatal(result.err)
	}
	return result
}

// Main runs a package's tests and then deletes the binaries they shared.
func Main(m *testing.M) {
	code := m.Run()
	_ = os.RemoveAll(buildFolder)
	os.Exit(code)
}

// StartZiva migrates a temporary database and starts the server
// on a loopback port allocated by the operating system. Cleanup interrupts
// the server and removes its temporary database with the test directory.
func StartZiva(t *testing.T) *Ziva {
	return startZiva(t, "")
}

// StartZivaWithCatalog starts disposable Ziva with the given read-only
// Catalog file.
func StartZivaWithCatalog(t *testing.T, catalogPath string) *Ziva {
	t.Helper()
	if catalogPath == "" {
		t.Fatal("Catalog path is required")
	}
	return startZiva(t, catalogPath)
}

func startZiva(t *testing.T, catalogPath string) *Ziva {
	t.Helper()
	temporary := t.TempDir()
	binary := built(t).ziva

	database := filepath.Join(temporary, "ziva.db")
	catalog := filepath.Join(temporary, "catalog.sqlite")

	logPath := filepath.Join(temporary, "server.log")
	logs, err := os.Create(logPath)
	if err != nil {
		t.Fatalf("creating disposable server log: %v", err)
	}
	args := []string{"--addr", "127.0.0.1:0", "--db", database, "--catalog", catalog}
	if catalogPath != "" {
		args[len(args)-1] = catalogPath
	}
	server := exec.Command(binary, args...)
	server.Stdout = io.Discard
	server.Stderr = logs
	if err := server.Start(); err != nil {
		_ = logs.Close()
		t.Fatalf("starting disposable Ziva server: %v", err)
	}
	t.Cleanup(func() {
		if server.Process == nil {
			return
		}
		_ = server.Process.Signal(os.Interrupt)
		done := make(chan error, 1)
		go func() { done <- server.Wait() }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = server.Process.Kill()
			<-done
		}
		_ = logs.Close()
	})

	instance := &Ziva{client: &http.Client{Timeout: time.Second}}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if instance.BaseURL == "" {
			logOutput, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatalf("reading disposable Ziva server log: %v", err)
			}
			if match := startupURL.FindSubmatch(logOutput); match != nil {
				instance.BaseURL = string(match[1])
			}
		}
		if instance.BaseURL != "" {
			response, err := instance.client.Get(instance.BaseURL + "/api/recipes")
			if err == nil {
				response.Body.Close()
				if response.StatusCode == http.StatusOK {
					return instance
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	logOutput, _ := os.ReadFile(logPath)
	t.Fatalf("disposable Ziva server did not become ready:\n%s", logOutput)
	return nil
}

// CatalogFixture creates the small Catalog used by Ziva's adapter tests from
// the committed SQL fixture. Python loads it, as this module has no SQLite driver.
func CatalogFixture(t *testing.T) string {
	t.Helper()
	schema, err := os.ReadFile(filepath.Join(repositoryRoot(), "apps", "ziva", "internal", "mealprep", "catalog", "testdata", "catalog.sql"))
	if err != nil {
		t.Fatalf("reading Catalog fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	load := exec.Command("python3", "-c", "import sqlite3, sys; sqlite3.connect(sys.argv[1]).executescript(sys.stdin.read())", path)
	load.Stdin = bytes.NewReader(schema)
	if output, err := load.CombinedOutput(); err != nil {
		t.Fatalf("loading Catalog fixture: %v\n%s", err, output)
	}
	return path
}

// BuildCLI returns the normal ziva-cli executable for integration tests to invoke
// as an agent would.
func BuildCLI(t *testing.T) string {
	t.Helper()
	return built(t).cli
}

// RunCLI invokes the built command with ZIVA_BASE_URL set to a disposable
// server. Extra arguments are passed to the executable unchanged.
func RunCLI(t *testing.T, binary, baseURL string, args ...string) string {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Env = envWithBaseURL(os.Environ(), baseURL)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("ziva-cli %s: %v\nstdout: %s\nstderr: %s", strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

// Request sends an optional JSON body to the disposable server and returns the
// response body. It is shared by integration tests that seed or verify data.
func (z *Ziva) Request(t *testing.T, method, path string, body any) json.RawMessage {
	t.Helper()
	var encoded io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encoding test API request: %v", err)
		}
		encoded = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, z.BaseURL+"/api/"+strings.TrimLeft(path, "/"), encoded)
	if err != nil {
		t.Fatalf("making test API request: %v", err)
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := z.client.Do(request)
	if err != nil {
		t.Fatalf("requesting Ziva API %s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("reading Ziva API response %s %s: %v", method, path, err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		t.Fatalf("Ziva API %s %s returned %s: %s", method, path, response.Status, data)
	}
	return data
}

// CreateRecipe creates a made-up recipe through Ziva's API and returns its ID
// and revision.
func (z *Ziva) CreateRecipe(t *testing.T, name string) Recipe {
	t.Helper()
	var recipe Recipe
	if err := json.Unmarshal(z.Request(t, http.MethodPost, "/recipes", map[string]any{"name": name}), &recipe); err != nil {
		t.Fatalf("decoding created recipe %q: %v", name, err)
	}
	if recipe.ID == 0 {
		t.Fatalf("created recipe %q has no id", name)
	}
	return recipe
}

var startupURL = regexp.MustCompile(`msg="ziva is running" url=(http://127\.0\.0\.1:[0-9]+) `)

func repositoryRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("cannot locate CLI test support source")
	}
	moduleDir := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
	return filepath.Clean(filepath.Join(moduleDir, "../.."))
}

func envWithBaseURL(environment []string, baseURL string) []string {
	result := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if strings.HasPrefix(entry, "ZIVA_BASE_URL=") {
			continue
		}
		result = append(result, entry)
	}
	return append(result, fmt.Sprintf("ZIVA_BASE_URL=%s", baseURL))
}
