// Shared HTTP middlewares: security headers and cross-site request checks.
package middleware

import (
	"net/http"

	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// SecurityHeaders adds the headers that keep a browser from misusing the
// API's answers:
//   - Content-Security-Policy "default-src 'none'; frame-ancestors 'none'":
//     the API only answers data, so a page must never run or frame it.
//   - X-Frame-Options DENY: the same "never inside a frame", for old browsers.
//   - X-Content-Type-Options nosniff: a file is what its Content-Type says.
//   - Referrer-Policy no-referrer: no address travels to other sites.
//   - Strict-Transport-Security (only with hsts, that is, in production
//     behind HTTPS): the browser only talks to Trazo over HTTPS for a year.
//
// The web app's own headers (its CSP allows its scripts and fonts) are set
// by the web server that serves it: see docs/specification.md.
func SecurityHeaders(hsts bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if hsts {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// CrossOrigin rejects requests that change data (POST, PUT, DELETE...) when a
// browser sends them from another site: the CSRF protection. It uses Go's
// http.CrossOriginProtection, which reads Sec-Fetch-Site (every browser since
// 2023) or compares Origin with Host. trusted are the addresses of the web app
// that may call the API from another origin (TRAZO_APP_URL).
func CrossOrigin(trusted []string, next http.Handler) (http.Handler, error) {
	p := http.NewCrossOriginProtection()
	for _, o := range trusted {
		if err := p.AddTrustedOrigin(o); err != nil {
			return nil, err
		}
	}
	p.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpjson.WriteError(w, http.StatusForbidden, "cross_origin", "requests from another site are not allowed")
	}))
	return p.Handler(next), nil
}
