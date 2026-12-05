package httpx

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// contentSecurityPolicy allows exactly what the SelfOps frontend needs: its own
// files plus Google Identity Services for sign-in. Motion sets inline styles,
// hence style-src 'unsafe-inline'.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' https://accounts.google.com/gsi/client; " +
	"style-src 'self' 'unsafe-inline' https://accounts.google.com/gsi/style; " +
	"img-src 'self' data: https://*.googleusercontent.com; " +
	"frame-src https://accounts.google.com/gsi/; " +
	"connect-src 'self' https://accounts.google.com/gsi/; " +
	"base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// SPA serves a built single-page app from dir. Existing files are served as
// they are (hashed /assets/ files are cached for a year). Any other path
// without a file extension gets index.html so client-side routes work on
// refresh; a missing file with an extension is a real 404.
func SPA(dir string) http.Handler {
	root := http.Dir(dir)
	files := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		if f, err := root.Open(clean); err == nil {
			info, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !info.IsDir() {
				if strings.HasPrefix(clean, "/assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		if path.Ext(clean) != "" {
			http.NotFound(w, r)
			return
		}
		index, err := os.ReadFile(filepath.Join(dir, "index.html"))
		if err != nil {
			http.Error(w, "frontend not built", http.StatusServiceUnavailable)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		if r.Method == http.MethodGet {
			_, _ = w.Write(index)
		}
	})
}
