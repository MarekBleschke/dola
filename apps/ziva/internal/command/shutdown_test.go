package command_test

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/command"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

// heldFrontend keeps a request in flight: reading a file blocks until release
// is closed.
type heldFrontend struct {
	files   fstest.MapFS
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func (f *heldFrontend) Open(name string) (fs.File, error) {
	f.once.Do(func() { close(f.entered) })
	<-f.release
	return f.files.Open(name)
}

func TestStoppingFinishesInFlightRequests(t *testing.T) {
	clearConfigEnv(t)
	frontend := &heldFrontend{
		files:   fstest.MapFS{"index.html": {Data: []byte("app shell")}},
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	running := start(t, frontend, "--addr", "127.0.0.1:0")

	type result struct {
		body string
		err  error
	}
	answered := make(chan result, 1)
	go func() {
		response, err := http.Get(running.url + "/")
		if err != nil {
			answered <- result{err: err}
			return
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		answered <- result{string(body), err}
	}()
	<-frontend.entered

	stopped := make(chan error, 1)
	go func() { stopped <- running.stop() }()

	select {
	case err := <-stopped:
		t.Fatalf("Run returned %v with a request in flight", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(frontend.release)

	got := <-answered
	if got.err != nil {
		t.Fatalf("in-flight request failed: %v", got.err)
	}
	if got.body != "app shell" {
		t.Errorf("body = %q, want the app shell", got.body)
	}
	if err := <-stopped; err != nil {
		t.Errorf("Run returned %v, want nil", err)
	}
}

func TestStoppingRefusesNewConnections(t *testing.T) {
	clearConfigEnv(t)
	running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0")

	if err := running.stop(); err != nil {
		t.Fatalf("Run returned %v, want nil", err)
	}

	if response, err := http.Get(running.url + "/"); err == nil {
		response.Body.Close()
		t.Error("server still answers after stopping")
	}
	if want := "ziva stopped"; !strings.Contains(running.log.String(), want) {
		t.Errorf("log does not contain %q:\n%s", want, running.log)
	}
}

func TestVersionPrintsToStdoutWithoutStarting(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := command.Run(t.Context(), []string{"--version", "--addr", "not an address"}, &stdout, &stderr, fstest.MapFS{})

	if err != nil {
		t.Fatalf("Run returned %v, want nil", err)
	}
	if got, want := stdout.String(), fmt.Sprintf("ziva dev\nschema %d\n", database.Version()); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want nothing", stderr.String())
	}
}

func TestVersionNeedsNoHomeDirectory(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("HOME", "")
	t.Setenv("XDG_DATA_HOME", "")

	err := command.Run(t.Context(), []string{"--version"}, io.Discard, io.Discard, fstest.MapFS{})

	if err != nil {
		t.Errorf("Run returned %v, want nil", err)
	}
}
