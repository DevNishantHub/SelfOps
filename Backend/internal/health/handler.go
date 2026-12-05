package health

import (
	"io"
	"net/http"
)

// Check reports that the API process can serve requests.
func Check(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, "{\"status\":\"ok\"}\n")
}
