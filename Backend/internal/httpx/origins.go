package httpx

import (
	"net/http"
	"net/url"
	"strings"
)

func frontendURL(raw string, referer bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || u.Fragment != "" {
		return false
	}
	if !referer && (u.Path != "" || u.RawQuery != "" || u.ForceQuery) {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "selfops-ten.vercel.app", "selfops.kumarnishant.me", "www.selfops.kumarnishant.me":
		return u.Scheme == "https" && (u.Port() == "" || u.Port() == "443")
	case "localhost", "127.0.0.1", "::1":
		return u.Scheme == "http" || u.Scheme == "https"
	}
	return false
}

// FrontendOnly checks Origin, falling back to Referer for same-origin browser
// requests through a frontend proxy. Authentication still protects user data.
func FrontendOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin")
		h.Add("Vary", "Referer")
		origins := r.Header.Values("Origin")
		refs := r.Header.Values("Referer")
		probe := (r.Method == "GET" || r.Method == "HEAD") &&
			(r.URL.Path == "/health" || r.URL.Path == "/health/ready")
		switch {
		case len(origins) == 1 && frontendURL(origins[0], false):
			h.Set("Access-Control-Allow-Origin", origins[0])
			h.Set("Access-Control-Expose-Headers", "X-Total-Count, X-Request-ID, Retry-After")
			if r.Method == "OPTIONS" && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		case len(origins) == 0 && len(refs) == 1 && frontendURL(refs[0], true):
		case len(origins) == 0 && len(refs) == 0 && probe:
		default:
			http.Error(w, "frontend origin forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
