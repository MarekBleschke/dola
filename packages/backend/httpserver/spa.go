package httpserver

import (
	"bytes"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

const (
	indexFile    = "index.html"
	hashedAssets = "assets/"
	// cacheRevalidate lets a client keep a file but check it before each use.
	cacheRevalidate = "no-cache"
	cacheLongTerm   = "public, max-age=31536000, immutable"
	// notBuiltPage names the app twice.
	notBuiltPage = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<title>%[1]s: frontend not built</title>
<h1>Frontend not built</h1>
<p>This %[1]s binary has no embedded UI. Run <code>mise run build</code>, then start it again.</p>
</html>
`
)

// spa serves the built UI. Files under assets/ carry a content hash in their
// name, so they never change; every other path is either a file that may
// change or a client-side route, which gets the app shell.
func spa(app string, frontend fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Cache-Control", cacheRevalidate)

		shell, err := fs.ReadFile(frontend, indexFile)
		if err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprintf(w, notBuiltPage, html.EscapeString(app))
			return
		}

		name := strings.Trim(r.URL.Path, "/")
		if name == "" {
			name = indexFile
		}

		content, err := readFile(frontend, name)
		switch {
		case err == nil && strings.HasPrefix(name, hashedAssets):
			w.Header().Set("Cache-Control", cacheLongTerm)
		case err != nil && strings.HasPrefix(name, hashedAssets):
			http.NotFound(w, r)
			return
		case err != nil:
			name, content = indexFile, shell
		}

		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(content))
	}
}

func readFile(frontend fs.FS, name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, fs.ErrInvalid
	}
	return fs.ReadFile(frontend, name)
}
