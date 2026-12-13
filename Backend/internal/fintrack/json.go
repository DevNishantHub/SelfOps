package fintrack

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/DevNishantHub/SelfOps/Backend/internal/userctx"
)

// maxBodyBytes caps request bodies so a huge upload cannot exhaust memory.
const maxBodyBytes = 1 << 20 // 1 MiB

// writeJSON sends v as a JSON response with the given HTTP status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("fintrack: write response: %v", err)
	}
}

// writeError sends {"error": "..."} with the given status code.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeStoreError maps an error from validation or the Store to the right HTTP
// response. Unknown errors are logged and shown as a generic 500, so database
// details never leak.
func writeStoreError(w http.ResponseWriter, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, verr.Msg)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, ErrDuplicateName):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrInUse), errors.Is(err, ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrUnknownReference):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, userctx.ErrNoUser):
		writeError(w, http.StatusUnauthorized, "authentication required")
	default:
		log.Printf("fintrack: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

// decodeJSON reads the request body into dst. It rejects unknown fields (so
// typos are caught) and trailing garbage, and returns a *ValidationError ready
// for writeStoreError.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return invalid("invalid JSON body: %v", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalid("request body must contain a single JSON object")
	}
	return nil
}
