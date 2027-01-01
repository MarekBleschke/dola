// Package httpserver is an app's HTTP server: huma owns /api, everything else is
// the embedded single-page app, and every request is checked first. See the
// README.md of packages/backend.
package httpserver

import (
	"encoding/json"
	"io/fs"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

const apiPrefix = "/api"

// APICache is how long a client may keep the API's answers, as a Cache-Control
// value.
type APICache string

const (
	// Revalidate lets a client keep an answer but check it before each use.
	Revalidate APICache = "no-cache"
	// NoStore keeps answers out of every cache.
	NoStore APICache = "no-store"
)

// Options are what differs between the apps' servers. App, Version and APICache
// are required.
type Options struct {
	// App is the app's name, as the API's title and the pages spell it.
	App string
	// Version is the build version, which /api/version reports.
	Version string
	// APICache applies to every answer under /api, and to refused requests.
	APICache APICache
	// Frontend is the built UI.
	Frontend fs.FS
	// AllowedHosts are host names to answer to besides loopback and Tailscale names.
	AllowedHosts []string
}

// requireAll panics when a required option is missing. That is a mistake in the
// app's code, not in its settings.
func (o Options) requireAll() {
	for name, value := range map[string]string{"App": o.App, "Version": o.Version, "APICache": string(o.APICache)} {
		if value == "" {
			panic("httpserver: Options." + name + " is required")
		}
	}
}

// Server routes requests to the API and the single-page app. Modules register
// their operations on API.
type Server struct {
	API     huma.API
	handler http.Handler
}

// New builds an app's Server, with the operations every app has: the one that
// reports its version and the liveness check.
func New(options Options) *Server {
	options.requireAll()
	caching := cacheControl(string(options.APICache))
	router := chi.NewRouter()
	server := &Server{handler: withRequestChecks(router, options.AllowedHosts, caching)}

	router.Route(apiPrefix, func(r chi.Router) {
		r.Use(caching)
		r.NotFound(problem(http.StatusNotFound))
		r.MethodNotAllowed(problem(http.StatusMethodNotAllowed))
		server.API = humachi.New(r, apiConfig(options.App))
	})
	router.Handle("/*", spa(options.App, options.Frontend))
	registerVersion(server.API, options.Version)
	registerHealth(server.API)

	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func apiConfig(app string) huma.Config {
	config := huma.DefaultConfig(app, "0.1.0")
	config.Servers = []*huma.Server{{URL: apiPrefix}}
	// The default hook adds a $schema field to every response body, which is
	// not part of the API contract.
	config.CreateHooks = nil
	return config
}

// problem answers requests that never reach a huma operation, so they get the
// same RFC 9457 errors as requests that do.
func problem(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, huma.ErrorModel{Title: http.StatusText(status), Status: status})
	}
}

// forbidden answers requests the request checks turn away, on any route.
func forbidden(detail string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, huma.ErrorModel{
			Title:  http.StatusText(http.StatusForbidden),
			Status: http.StatusForbidden,
			Detail: detail,
		})
	})
}

func writeProblem(w http.ResponseWriter, body huma.ErrorModel) {
	w.Header().Set("Content-Type", body.ContentType("application/json"))
	w.WriteHeader(body.Status)
	_ = json.NewEncoder(w).Encode(body)
}

// cacheControl sets the Cache-Control of every answer to value.
func cacheControl(value string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", value)
			next.ServeHTTP(w, r)
		})
	}
}
