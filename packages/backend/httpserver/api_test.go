package httpserver_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/packages/backend/httpserver"
)

// options describe a server for an app called pantry.
func options(frontend fs.FS, allowedHosts ...string) httpserver.Options {
	return httpserver.Options{
		App:          "pantry",
		Version:      "v1.2.3",
		APICache:     httpserver.Revalidate,
		Frontend:     frontend,
		AllowedHosts: allowedHosts,
	}
}

func newServer(frontend fs.FS, allowedHosts ...string) *httpserver.Server {
	return httpserver.New(options(frontend, allowedHosts...))
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil))
	return rec
}

func TestOpenAPIDocumentIsServedAsVersion31(t *testing.T) {
	server := newServer(fstest.MapFS{})

	rec := get(t, server, "/api/openapi.json")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var doc struct {
		OpenAPI string `json:"openapi"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decoding document: %v", err)
	}
	if doc.OpenAPI != "3.1.0" {
		t.Errorf("openapi = %q, want 3.1.0", doc.OpenAPI)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
}

func TestDocsAreServed(t *testing.T) {
	server := newServer(fstest.MapFS{})

	rec := get(t, server, "/api/docs")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "/api/openapi") {
		t.Errorf("docs page does not point at the API's document:\n%s", rec.Body)
	}
}

func TestOperationResponsesAreNotCached(t *testing.T) {
	server := newServer(fstest.MapFS{})
	huma.Get(server.API, "/probe", func(context.Context, *struct{}) (*struct{}, error) {
		return nil, nil
	})

	rec := get(t, server, "/api/probe")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
}

func assertProblem(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
	var problem struct {
		Title  string `json:"title"`
		Status int    `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decoding problem: %v", err)
	}
	if problem.Status != status || problem.Title == "" {
		t.Errorf("problem = %+v, want status %d and a title", problem, status)
	}
}

func TestOperationErrorsAreProblemJSON(t *testing.T) {
	server := newServer(fstest.MapFS{})
	huma.Get(server.API, "/probe", func(context.Context, *struct{}) (*struct{}, error) {
		return nil, huma.Error404NotFound("no such thing")
	})

	assertProblem(t, get(t, server, "/api/probe"), http.StatusNotFound)
}

func TestUnknownAPIPathIsAProblemNotTheApp(t *testing.T) {
	server := newServer(fstest.MapFS{"index.html": {Data: []byte("<h1>app</h1>")}})

	assertProblem(t, get(t, server, "/api/nope"), http.StatusNotFound)
}

func TestWrongAPIMethodIsAProblem(t *testing.T) {
	server := newServer(fstest.MapFS{})
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://localhost/api/openapi.json", nil))

	assertProblem(t, rec, http.StatusMethodNotAllowed)
}

func TestVersionReportsTheBuildVersion(t *testing.T) {
	server := newServer(fstest.MapFS{})

	rec := get(t, server, "/api/version")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if len(body) != 1 || body["version"] != "v1.2.3" {
		t.Errorf("body = %v, want only version v1.2.3", body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
}

// The liveness check answers for the server itself, so it must succeed with
// nothing behind it: no module registered, and no app data.
func TestHealthAnswersThatTheServerIsReachable(t *testing.T) {
	server := newServer(fstest.MapFS{})

	rec := get(t, server, "/api/health")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if len(body) != 1 || body["status"] != "ok" {
		t.Errorf(`body = %v, want only status "ok"`, body)
	}
}

func TestTheAPIIsNamedAfterTheApp(t *testing.T) {
	info := newServer(fstest.MapFS{}).API.OpenAPI().Info

	if info.Title != "pantry" {
		t.Errorf("title = %q, want pantry", info.Title)
	}
}

func TestEveryAPIAnswerFollowsTheAppsCachingRule(t *testing.T) {
	opts := options(builtFrontend())
	opts.APICache = httpserver.NoStore
	server := httpserver.New(opts)
	crossSite := request(http.MethodPost, "/api/version", "localhost")
	crossSite.Header.Set("Sec-Fetch-Site", "cross-site")

	for name, r := range map[string]*http.Request{
		"an operation":         request(http.MethodGet, "/api/version", "localhost"),
		"the document":         request(http.MethodGet, "/api/openapi.json", "localhost"),
		"an unknown path":      request(http.MethodGet, "/api/nope", "localhost"),
		"a wrong method":       request(http.MethodPost, "/api/version", "localhost"),
		"a refused host":       request(http.MethodGet, "/api/version", "evil.example"),
		"a cross-origin write": crossSite,
	} {
		if got := serve(server, r).Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", name, got)
		}
	}
	if got := get(t, server, "/").Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("the app shell: Cache-Control = %q, want no-cache", got)
	}
}

// A missing setting is a mistake in the app's code, so it can't start.
func TestTheNameVersionAndCachingRuleAreRequired(t *testing.T) {
	for name, remove := range map[string]func(*httpserver.Options){
		"App":      func(o *httpserver.Options) { o.App = "" },
		"Version":  func(o *httpserver.Options) { o.Version = "" },
		"APICache": func(o *httpserver.Options) { o.APICache = "" },
	} {
		t.Run(name, func(t *testing.T) {
			opts := options(fstest.MapFS{})
			remove(&opts)
			defer func() {
				if message, _ := recover().(string); !strings.Contains(message, name) {
					t.Errorf("New panicked with %q, want it to name %s", message, name)
				}
			}()
			httpserver.New(opts)
		})
	}
}
