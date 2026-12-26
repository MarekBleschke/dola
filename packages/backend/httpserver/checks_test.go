package httpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

// routes has one path per side of the server, because the request checks must
// cover both.
var routes = []string{"/api/openapi.json", "/"}

func request(method, path, host string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	r.Host = host
	return r
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func assertForbidden(t *testing.T, rec *httptest.ResponseRecorder, detail string) {
	t.Helper()
	assertProblem(t, rec, http.StatusForbidden)
	var problem struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decoding problem: %v", err)
	}
	if problem.Detail != detail {
		t.Errorf("detail = %q, want %q", problem.Detail, detail)
	}
}

func TestAllowedHostsReachEveryRoute(t *testing.T) {
	server := newServer(builtFrontend(), "pantry.lan", "Kitchen.Example:9000", "[fd7a::1]")
	hosts := []string{
		"localhost",
		"localhost:8580",
		"LOCALHOST:8580",
		"127.0.0.1",
		"127.0.0.1:1234",
		"[::1]",
		"[::1]:8580",
		"station.tailnet.ts.net",
		"station.tailnet.ts.net:443",
		"Station.Tailnet.TS.NET",
		"pantry.lan",
		"pantry.lan:8580",
		"kitchen.example",
		"[fd7a::1]:8580",
	}
	for _, host := range hosts {
		for _, path := range routes {
			t.Run(host+path, func(t *testing.T) {
				rec := serve(server, request(http.MethodGet, path, host))

				if rec.Code != http.StatusOK {
					t.Errorf("status = %d, want 200", rec.Code)
				}
			})
		}
	}
}

func TestCrossSiteWritesAreForbiddenOnEveryRoute(t *testing.T) {
	server := newServer(builtFrontend())
	headers := []map[string]string{
		{"Sec-Fetch-Site": "cross-site"},
		{"Sec-Fetch-Site": "same-site"},
		{"Origin": "https://evil.example"},
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, header := range headers {
			for _, path := range routes {
				t.Run(method+path, func(t *testing.T) {
					r := request(method, path, "localhost:8580")
					for name, value := range header {
						r.Header.Set(name, value)
					}

					assertForbidden(t, serve(server, r), "cross-origin request rejected")
				})
			}
		}
	}
}

func TestCrossSiteReadsAreAllowed(t *testing.T) {
	server := newServer(builtFrontend())
	for _, path := range routes {
		t.Run(path, func(t *testing.T) {
			r := request(http.MethodGet, path, "localhost:8580")
			r.Header.Set("Sec-Fetch-Site", "cross-site")

			if rec := serve(server, r); rec.Code != http.StatusOK {
				t.Errorf("status = %d, want 200", rec.Code)
			}
		})
	}
}

func TestSameOriginWritesReachTheHandler(t *testing.T) {
	server := newServer(builtFrontend())
	huma.Post(server.API, "/probe", func(context.Context, *struct{}) (*struct{}, error) {
		return nil, nil
	})
	headers := []map[string]string{
		{"Sec-Fetch-Site": "same-origin"},
		{"Origin": "https://station.tailnet.ts.net"},
		{},
	}
	for _, header := range headers {
		r := request(http.MethodPost, "/api/probe", "station.tailnet.ts.net")
		for name, value := range header {
			r.Header.Set(name, value)
		}

		if rec := serve(server, r); rec.Code != http.StatusNoContent {
			t.Errorf("headers %v: status = %d, want 204", header, rec.Code)
		}
	}
}

func TestTheHostAllowlistRunsBeforeCrossOriginProtection(t *testing.T) {
	server := newServer(builtFrontend())
	r := request(http.MethodPost, "/api/openapi.json", "example.com")
	r.Header.Set("Sec-Fetch-Site", "cross-site")

	assertForbidden(t, serve(server, r), "host not allowed")
}

func TestUnknownHostsAreForbiddenOnEveryRoute(t *testing.T) {
	server := newServer(builtFrontend(), "pantry.lan", "")
	hosts := []string{
		"",
		"example.com",
		"example.com:8580",
		"ts.net",
		"evilts.net",
		"ts.net.example.com",
		"localhost.example.com",
		"127.0.0.1.example.com",
		"127.0.0.2",
		"0.0.0.0:8580",
		"sub.pantry.lan",
	}
	for _, host := range hosts {
		for _, path := range routes {
			t.Run(host+path, func(t *testing.T) {
				rec := serve(server, request(http.MethodGet, path, host))

				assertForbidden(t, rec, "host not allowed")
			})
		}
	}
}
