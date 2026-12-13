package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg" // registered so image.DecodeConfig can check uploads
	_ "image/png"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/DevNishantHub/SelfOps/Backend/internal/userctx"
)

const (
	maxJSONBytes   = 8 << 10
	maxAvatarBytes = 256 << 10 // the app sends a ~256px JPEG, far below this
	maxAvatarSide  = 1024
)

// Handler serves the account API. Every route sits behind sign-in; the user
// management routes also require the admin.
//
//	GET    /account/me             the signed-in user's profile and settings
//	PATCH  /account/me             change the display name
//	PUT    /account/me/avatar      upload a PNG or JPEG picture (raw body)
//	DELETE /account/me/avatar      remove the picture
//	GET    /account/users          admin: everyone with access
//	POST   /account/users          admin: give a Gmail address access
//	PATCH  /account/users/{id}     admin: switch access on or off
//	DELETE /account/users/{id}     admin: remove a user and their records
type Handler struct{ store *PostgresStore }

// NewHandler builds the account handler.
func NewHandler(store *PostgresStore) *Handler { return &Handler{store: store} }

// Register adds the routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /account/me", h.me)
	mux.HandleFunc("PATCH /account/me", h.updateMe)
	mux.HandleFunc("PUT /account/me/avatar", h.setAvatar)
	mux.HandleFunc("DELETE /account/me/avatar", h.clearAvatar)
	mux.HandleFunc("GET /account/users", h.admin(h.listUsers))
	mux.HandleFunc("POST /account/users", h.admin(h.addUser))
	mux.HandleFunc("PATCH /account/users/{id}", h.admin(h.patchUser))
	mux.HandleFunc("DELETE /account/users/{id}", h.admin(h.deleteUser))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("users: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeStoreError(w http.ResponseWriter, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, verr.Msg)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, ErrExists):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrProtected):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, userctx.ErrNoUser):
		writeError(w, http.StatusUnauthorized, "authentication required")
	default:
		log.Printf("users: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return invalid("invalid JSON body")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalid("request body must contain a single JSON object")
	}
	return nil
}

// admin lets a request through only when the signed-in user is the admin. The
// role is read from the database on every call, never from the token.
func (h *Handler) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := userctx.ID(r.Context())
		if err != nil {
			writeStoreError(w, err)
			return
		}
		u, err := h.store.Get(r.Context(), id)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		if !u.IsAdmin() {
			writeError(w, http.StatusForbidden, "admin access required")
			return
		}
		next(w, r)
	}
}

func (h *Handler) current(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := userctx.ID(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return 0, false
	}
	return id, true
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	id, ok := h.current(w, r)
	if !ok {
		return
	}
	u, err := h.store.GetWithAvatar(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	id, ok := h.current(w, r)
	if !ok {
		return
	}
	var in struct {
		Name *string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		writeStoreError(w, err)
		return
	}
	if in.Name == nil {
		writeStoreError(w, invalid("name is required"))
		return
	}
	name, err := CleanName(*in.Name)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	u, err := h.store.UpdateProfile(r.Context(), id, name)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// checkImage accepts only a real PNG or JPEG of a sensible size, judged by its
// bytes and not by what the client claims.
func checkImage(data []byte) (string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") {
		return "", invalid("the picture must be a PNG or JPEG image")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxAvatarSide || cfg.Height > maxAvatarSide {
		return "", invalid("the picture must be at most %d by %d pixels", maxAvatarSide, maxAvatarSide)
	}
	return "image/" + format, nil
}

func (h *Handler) setAvatar(w http.ResponseWriter, r *http.Request) {
	id, ok := h.current(w, r)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAvatarBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "the picture is too large (256 KB at most)")
			return
		}
		writeStoreError(w, invalid("could not read the picture"))
		return
	}
	mime, err := checkImage(data)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	u, err := h.store.SetAvatar(r.Context(), id, data, mime)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) clearAvatar(w http.ResponseWriter, r *http.Request) {
	id, ok := h.current(w, r)
	if !ok {
		return
	}
	u, err := h.store.SetAvatar(r.Context(), id, nil, "")
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	all, err := h.store.List(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, all)
}

func (h *Handler) addUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(w, r, &in); err != nil {
		writeStoreError(w, err)
		return
	}
	email, err := ValidAccessEmail(in.Email)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	u, err := h.store.Add(r.Context(), email)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id must be a positive number")
		return 0, false
	}
	return id, true
}

func (h *Handler) patchUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Active *bool `json:"active"`
	}
	if err := decode(w, r, &in); err != nil {
		writeStoreError(w, err)
		return
	}
	if in.Active == nil {
		writeStoreError(w, invalid("active must be true or false"))
		return
	}
	u, err := h.store.SetActive(r.Context(), id, *in.Active)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.Delete(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
