package testsupport

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"
)

// LosingAnswers puts a proxy in front of the server and returns its address. It
// passes every request on, but drops the connection instead of handing over the
// answers to the first count changes, which Ziva has then carried out.
func (z *Ziva) LosingAnswers(t *testing.T, count int) string {
	t.Helper()
	target, err := url.Parse(z.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && count > 0 {
			count--
			proxy.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler)
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return server.URL
}
