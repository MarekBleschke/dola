package httpserver

import (
	"net"
	"net/http"
	"slices"
	"strings"
)

// tailnetSuffix ends every host name Tailscale hands out.
const tailnetSuffix = ".ts.net"

var loopbackNames = []string{"localhost", "127.0.0.1", "::1"}

// withRequestChecks guards next, because the apps have no auth: only the
// network and these checks stand between a hostile web page and the data. The Host
// comes first because cross-origin protection compares Origin against it. Refusals
// go through caching.
func withRequestChecks(next http.Handler, allowedHosts []string, caching func(http.Handler) http.Handler) http.Handler {
	crossOrigin := http.NewCrossOriginProtection()
	crossOrigin.SetDenyHandler(caching(forbidden("cross-origin request rejected")))
	return hostAllowlist(crossOrigin.Handler(next), allowedHosts, caching(forbidden("host not allowed")))
}

// hostAllowlist stops DNS rebinding, where a hostile name resolves to this
// machine and the browser treats the app as part of that name's site.
func hostAllowlist(next http.Handler, extras []string, reject http.Handler) http.Handler {
	allowed := slices.Clone(loopbackNames)
	for _, extra := range extras {
		if name := hostName(extra); name != "" {
			allowed = append(allowed, name)
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := hostName(r.Host)
		if slices.Contains(allowed, name) || strings.HasSuffix(name, tailnetSuffix) {
			next.ServeHTTP(w, r)
			return
		}
		reject.ServeHTTP(w, r)
	})
}

// hostName reduces a Host value to the name it compares by: lower case, with
// no port and no IPv6 brackets.
func hostName(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}
