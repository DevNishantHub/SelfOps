package httpx

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLimiterBlocksThenRecovers(t *testing.T) {
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	l := NewLimiter(2, time.Minute)
	l.now = func() time.Time { return now }
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	h := l.Middleware(ok)
	hit := func(addr string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/auth/google", nil)
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if hit("1.2.3.4:1").Code != 204 || hit("1.2.3.4:2").Code != 204 {
		t.Fatal("requests within the limit must pass")
	}
	blocked := hit("1.2.3.4:3")
	if blocked.Code != 429 || blocked.Header().Get("Retry-After") == "" {
		t.Fatalf("over the limit = %d, Retry-After %q", blocked.Code, blocked.Header().Get("Retry-After"))
	}
	if hit("5.6.7.8:1").Code != 204 {
		t.Fatal("another client must not be affected")
	}
	now = now.Add(61 * time.Second)
	if hit("1.2.3.4:4").Code != 204 {
		t.Fatal("the limit must reset after the window")
	}
}

func TestLimiterTrustsForwardedForOnlyWhenAsked(t *testing.T) {
	l := NewLimiter(1, time.Minute)
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:99"
	r.Header.Set("X-Forwarded-For", "9.9.9.9, 10.0.0.1")
	if got := l.clientIP(r); got != "10.0.0.1" {
		t.Fatalf("untrusted proxy: key = %q, want the socket address", got)
	}
	l.TrustProxy = true
	if got := l.clientIP(r); got != "9.9.9.9" {
		t.Fatalf("trusted proxy: key = %q, want 9.9.9.9", got)
	}
}

func TestChainOrderAndRecover(t *testing.T) {
	var order []string
	mw := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}
	boom := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })
	h := Chain(boom, RequestID(), mw("a"), Recover(), Logger(), mw("b"), SecurityHeaders())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 500 || strings.Join(order, "") != "ab" {
		t.Fatalf("status %d, order %v", w.Code, order)
	}
	if w.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing request id")
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := SecurityHeaders()(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Strict-Transport-Security") != "" {
		t.Fatalf("plain HTTP headers: %v", w.Header())
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Header().Get("Strict-Transport-Security") == "" {
		t.Fatal("HSTS missing over HTTPS")
	}
}

func TestSPA(t *testing.T) {
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "assets"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "index.html"), []byte("<div id=root></div>"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o644))
	h := SPA(dir)
	get := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	if w := get("GET", "/dashboard/tasks/5"); w.Code != 200 || !strings.Contains(w.Body.String(), "root") ||
		w.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("client route = %d %q", w.Code, w.Body)
	}
	if w := get("GET", "/assets/app.js"); w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset = %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
	if w := get("GET", "/assets/missing.js"); w.Code != 404 {
		t.Fatalf("missing file = %d, want 404", w.Code)
	}
	if w := get("GET", "/../../etc/passwd"); w.Code == 200 && strings.Contains(w.Body.String(), "root:") {
		t.Fatal("path traversal")
	}
	if w := get("POST", "/"); w.Code != 405 {
		t.Fatalf("POST = %d, want 405", w.Code)
	}
}
