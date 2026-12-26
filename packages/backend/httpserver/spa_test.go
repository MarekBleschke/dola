package httpserver_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const longTerm = "public, max-age=31536000, immutable"

func builtFrontend() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("<h1>app shell</h1>")},
		"assets/index-abc.js":  {Data: []byte("console.log('app')")},
		"assets/index-abc.css": {Data: []byte("h1{}")},
		"icon.svg":             {Data: []byte("<svg></svg>")},
	}
}

func TestAppShellIsServedNoCache(t *testing.T) {
	for _, path := range []string{"/", "/index.html"} {
		t.Run(path, func(t *testing.T) {
			rec := get(t, newServer(builtFrontend()), path)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "app shell") {
				t.Errorf("body = %q, want the app shell", rec.Body)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
				t.Errorf("Cache-Control = %q, want no-cache", got)
			}
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
				t.Errorf("Content-Type = %q, want text/html", got)
			}
		})
	}
}

func TestClientRoutesFallBackToTheAppShell(t *testing.T) {
	for _, path := range []string{"/guide", "/plans/7", "/recipes/3/", "/assets"} {
		t.Run(path, func(t *testing.T) {
			rec := get(t, newServer(builtFrontend()), path)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "app shell") {
				t.Errorf("body = %q, want the app shell", rec.Body)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
				t.Errorf("Cache-Control = %q, want no-cache", got)
			}
		})
	}
}

func TestHashedAssetsAreCachedLongTerm(t *testing.T) {
	rec := get(t, newServer(builtFrontend()), "/assets/index-abc.js")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "console.log('app')" {
		t.Errorf("body = %q, want the asset", rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != longTerm {
		t.Errorf("Cache-Control = %q, want %q", got, longTerm)
	}
}

func TestUnhashedFilesAreNotCachedLongTerm(t *testing.T) {
	rec := get(t, newServer(builtFrontend()), "/icon.svg")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
}

func TestMissingAssetIsNotFoundNotTheAppShell(t *testing.T) {
	rec := get(t, newServer(builtFrontend()), "/assets/index-old.js")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got == longTerm {
		t.Errorf("a 404 must not be cached long-term")
	}
}

func TestHeadIsAnsweredWithoutABody(t *testing.T) {
	rec := httptest.NewRecorder()

	newServer(builtFrontend()).ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "http://localhost/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want none", rec.Body)
	}
}

func TestWritesToTheAppAreRejected(t *testing.T) {
	rec := httptest.NewRecorder()

	newServer(builtFrontend()).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://localhost/guide", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestWithoutABuiltFrontendEveryPageSaysSo(t *testing.T) {
	frontend := fstest.MapFS{".gitkeep": {}}

	for _, path := range []string{"/", "/guide"} {
		t.Run(path, func(t *testing.T) {
			rec := get(t, newServer(frontend), path)

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", rec.Code)
			}
			if !strings.Contains(strings.ToLower(rec.Body.String()), "pantry: frontend not built") {
				t.Errorf("body = %q, want pantry's frontend not built page", rec.Body)
			}
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
				t.Errorf("Content-Type = %q, want text/html", got)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
				t.Errorf("Cache-Control = %q, want no-cache", got)
			}
		})
	}
}

func TestAPIStillWorksWithoutABuiltFrontend(t *testing.T) {
	rec := get(t, newServer(fstest.MapFS{}), "/api/openapi.json")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}
