package command_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/command"
)

func TestAPIDocumentCarriesATagPerModule(t *testing.T) {
	rec := httptest.NewRecorder()

	command.NewServer(fstest.MapFS{}, nil, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://localhost/api/openapi.json", nil))

	var doc struct {
		Tags []struct {
			Name string `json:"name"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decoding document: %v", err)
	}
	if len(doc.Tags) != 2 || doc.Tags[0].Name != "mealprep" || doc.Tags[1].Name != "intake" {
		t.Errorf("tags = %+v, want mealprep and intake", doc.Tags)
	}
}

func TestServerReportsTheBuildVersion(t *testing.T) {
	rec := httptest.NewRecorder()

	command.NewServer(fstest.MapFS{}, nil, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://localhost/api/version", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var body struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	// Tests are not built with -ldflags, so the version is the default.
	if body.Version != "dev" {
		t.Errorf("version = %q, want dev", body.Version)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

func TestRunServesTheAppUntilCancelled(t *testing.T) {
	clearConfigEnv(t)
	addr := freeAddr(t)
	frontend := fstest.MapFS{"index.html": {Data: []byte("app shell")}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)

	go func() { done <- command.Run(ctx, []string{"--addr", addr}, io.Discard, io.Discard, frontend) }()

	var body []byte
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		response, err := http.Get("http://" + addr + "/")
		if err != nil {
			continue
		}
		body, _ = io.ReadAll(response.Body)
		response.Body.Close()
		break
	}
	if string(body) != "app shell" {
		t.Fatalf("body = %q, want the app shell", body)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after cancellation")
	}
}

func TestRunReportsAnUnusableAddress(t *testing.T) {
	clearConfigEnv(t)

	err := command.Run(t.Context(), []string{"--addr", "not an address"}, io.Discard, io.Discard, fstest.MapFS{})

	if err == nil {
		t.Fatal("Run returned nil, want an error")
	}
}

func TestRunReportsAnUnusableLocale(t *testing.T) {
	err := command.Run(t.Context(), []string{"--addr", "127.0.0.1:0", "--locale", "not a locale"}, io.Discard, io.Discard, fstest.MapFS{})

	if err == nil {
		t.Fatal("Run returned nil, want an error")
	}
}

func TestRunRejectsUnknownFlags(t *testing.T) {
	err := command.Run(t.Context(), []string{"--nope"}, io.Discard, io.Discard, fstest.MapFS{})

	if err == nil {
		t.Fatal("Run returned nil, want an error")
	}
}
