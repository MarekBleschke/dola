package command_test

import (
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/command"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

func newServer(t *testing.T, allowedHosts ...string) http.Handler {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeDatabase(t, db) })
	frontend := fstest.MapFS{
		"index.html":             {Data: []byte("app shell")},
		"sw.js":                  {Data: []byte("service worker")},
		"assets/index-a1b2c3.js": {Data: []byte("script")},
	}
	return command.NewServer(frontend, db, time.Now, allowedHosts...)
}

func closeDatabase(t *testing.T, db *sql.DB) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Error(err)
	}
}

// send makes a request to path, which starts with a host, such as localhost/api.
func send(server http.Handler, method, url string, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://"+url, nil)
	for i := 0; i < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	return response
}

func TestRefusedRequestsGetAProblemThatIsNotStored(t *testing.T) {
	server := newServer(t)
	for name, tt := range map[string]struct {
		response *httptest.ResponseRecorder
		status   int
	}{
		"another host":     {send(server, http.MethodGet, "mera.example/api/bills"), http.StatusForbidden},
		"another origin":   {send(server, http.MethodPost, "localhost/api/bills", "Origin", "https://evil.example"), http.StatusForbidden},
		"unknown API path": {send(server, http.MethodGet, "localhost/api/nope"), http.StatusNotFound},
		"wrong method":     {send(server, http.MethodDelete, "localhost/api/bills"), http.StatusMethodNotAllowed},
		"invalid request":  {send(server, http.MethodGet, "localhost/api/months/nope/budget"), http.StatusUnprocessableEntity},
	} {
		t.Run(name, func(t *testing.T) {
			var problem struct{ Status int }
			if err := json.Unmarshal(tt.response.Body.Bytes(), &problem); err != nil {
				t.Fatalf("body %q: %v", tt.response.Body, err)
			}
			if tt.response.Code != tt.status || problem.Status != tt.status {
				t.Errorf("status = %d, problem status %d, want %d", tt.response.Code, problem.Status, tt.status)
			}
			if got := tt.response.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q", got)
			}
			if got := tt.response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

func TestAPIAnswersAreNotStored(t *testing.T) {
	server := newServer(t)
	for _, path := range []string{"/api/bills", "/api/months/2026-02/budget", "/api/version", "/api/openapi.json"} {
		response := send(server, http.MethodGet, "localhost"+path)
		if got := response.Header().Get("Cache-Control"); response.Code != http.StatusOK || got != "no-store" {
			t.Errorf("%s: status %d, Cache-Control %q, want 200 and no-store", path, response.Code, got)
		}
	}
}

func TestNamedHostsAreAllowed(t *testing.T) {
	server := newServer(t, "mera.example")
	if response := send(server, http.MethodGet, "mera.example/api/bills"); response.Code != http.StatusOK {
		t.Errorf("status = %d, want 200: %s", response.Code, response.Body)
	}
}

func TestTheUIIsServedWithItsCachingRules(t *testing.T) {
	server := newServer(t)
	for path, want := range map[string]struct{ body, cache string }{
		"/":                       {"app shell", "no-cache"},
		"/sw.js":                  {"service worker", "no-cache"},
		"/assets/index-a1b2c3.js": {"script", "public, max-age=31536000, immutable"},
		"/an/unknown/page":        {"app shell", "no-cache"},
	} {
		response := send(server, http.MethodGet, "localhost"+path)
		if response.Code != http.StatusOK || response.Body.String() != want.body {
			t.Errorf("%s: status %d, body %q, want 200 and %q", path, response.Code, response.Body, want.body)
		}
		if got := response.Header().Get("Cache-Control"); got != want.cache {
			t.Errorf("%s: Cache-Control = %q, want %q", path, got, want.cache)
		}
	}
}

func TestVersionReportsTheBuild(t *testing.T) {
	response := send(newServer(t), http.MethodGet, "localhost/api/version")
	// Tests are not built with -ldflags, so the version is the default.
	if got := strings.TrimSpace(response.Body.String()); response.Code != http.StatusOK || got != `{"version":"dev"}` {
		t.Errorf("status %d, body %s, want the version dev", response.Code, got)
	}
}

func TestTheAPIDocumentIsRelativeToItsBaseAddress(t *testing.T) {
	response := send(newServer(t), http.MethodGet, "localhost/api/openapi.json")
	var document struct {
		Servers []struct{ URL string }
		Paths   map[string]any
	}
	if err := json.Unmarshal(response.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Servers) != 1 || document.Servers[0].URL != "/api" {
		t.Errorf("servers = %+v, want /api", document.Servers)
	}
	if document.Paths["/months/{month}/budget"] == nil {
		t.Error("the document has no /months/{month}/budget")
	}
	for path := range document.Paths {
		if strings.HasPrefix(path, "/api") {
			t.Errorf("%s repeats the base address", path)
		}
	}
}

func TestTheOperationsOfAModuleHaveItsTag(t *testing.T) {
	document := command.NewServer(nil, nil, nil).API.OpenAPI()
	modules := map[string]*regexp.Regexp{
		"ledger": regexp.MustCompile(`^/(months/\{month\}/(budget|snapshot|status)|budget-entr|snapshot-item)`),
		"plans":  regexp.MustCompile(`^/(fwn|bills?)(/|-|$)`),
	}
	var tags []string
	for _, tag := range document.Tags {
		tags = append(tags, tag.Name)
	}
	if want := slices.Sorted(maps.Keys(modules)); !slices.Equal(slices.Sorted(slices.Values(tags)), want) {
		t.Errorf("tags = %q, want %q", tags, want)
	}
	for path, item := range document.Paths {
		var want []string
		for module, paths := range modules {
			if paths.MatchString(path) {
				want = append(want, module)
			}
		}
		for _, operation := range []*huma.Operation{item.Get, item.Put, item.Post, item.Delete, item.Patch} {
			if operation != nil && !slices.Equal(operation.Tags, want) {
				t.Errorf("%s has tags %q, want %q", operation.OperationID, operation.Tags, want)
			}
		}
	}
}
