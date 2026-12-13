package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFrontendOnly(t *testing.T) {
	handler := FrontendOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, tc := range []struct {
		origin, ref, method, path string
		code                      int
	}{
		{"https://selfops-ten.vercel.app", "", "GET", "/auth/client-id", 200},
		{"https://www.selfops.kumarnishant.me", "", "POST", "/auth/google", 200},
		{"", "https://selfops.kumarnishant.me/dashboard", "GET", "/fintrack/accounts", 200},
		{"http://localhost:5173", "", "OPTIONS", "/fintrack/accounts", 204},
		{"https://other.example", "https://selfops.kumarnishant.me", "POST", "/auth/google", 403},
		{"https://selfops-ten.vercel.app.other.example", "", "OPTIONS", "/auth/google", 403},
		{"null", "", "GET", "/health", 403},
		{"", "", "GET", "/auth/client-id", 403},
		{"", "", "GET", "/health/ready", 200},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		if tc.ref != "" {
			r.Header.Set("Referer", tc.ref)
		}
		if tc.method == "OPTIONS" {
			r.Header.Set("Access-Control-Request-Method", "POST")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Errorf("%+v got %d", tc, w.Code)
		}
		want := tc.origin
		if tc.code == 403 {
			want = ""
		}
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("%+v allow origin %q", tc, got)
		}
	}
}
