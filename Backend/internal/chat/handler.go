package chat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"
)

const (
	maxBody      = 256 << 10        // bytes accepted in one request
	replyTimeout = 50 * time.Second // longest one chat reply may take
)

// Handler serves the chat endpoints. It is built with a nil Agent when no
// Gemini key is configured, in which case chatting answers 503 and /chat/status
// reports "enabled": false.
type Handler struct {
	Agent *Agent
	Model string
}

// Register adds the chat routes to mux (they must be mounted behind sign-in):
//
//	GET  /chat/status    {"enabled": true|false, "model": "..."}
//	POST /chat/messages  {"messages":[{"role","text"}], "timezone":"Asia/Kolkata"}
//	                     -> {"reply": "Markdown", "actions": [...], "widgets": [...]}
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /chat/status", h.status)
	mux.HandleFunc("POST /chat/messages", h.messages)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("chat: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *Handler) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"enabled": h.Agent != nil, "money_enabled": h.Agent != nil && h.Agent.Finance != nil, "model": h.Model})
}

type messagesRequest struct {
	Messages []Message `json:"messages"`
	Timezone string    `json:"timezone"`
}

// messages handles POST /chat/messages: one user message in, one reply out.
// The web app sends the recent conversation each time.
func (h *Handler) messages(w http.ResponseWriter, r *http.Request) {
	if h.Agent == nil {
		writeError(w, http.StatusServiceUnavailable, "The chat agent is not set up. Add GEMINI_API_KEY to Backend/.env and restart the API.")
		return
	}
	var req messagesRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request body must contain a single JSON object")
		return
	}

	// The default server write timeout (30s) is shorter than a multi-step reply.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(replyTimeout + 5*time.Second))
	ctx, cancel := contextWithTimeout(r, replyTimeout)
	defer cancel()

	res, err := h.Agent.Reply(ctx, req.Messages, req.Timezone)
	switch {
	case err == nil:
		if res.Actions == nil {
			res.Actions = []Action{}
		}
		writeJSON(w, http.StatusOK, res)
	case IsUserInput(err):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrBusy):
		w.Header().Set("Retry-After", "30")
		writeError(w, http.StatusTooManyRequests, "The AI service is busy (free-tier limit). Wait about a minute and try again.")
	case ctx.Err() != nil:
		writeError(w, http.StatusGatewayTimeout, "The AI service took too long to answer. Try again.")
	default:
		// Details (which may mention the model or quota) go to the log only.
		log.Printf("chat: reply failed: %v", err)
		var apiErr *APIError
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden || apiErr.Status == http.StatusBadRequest || apiErr.Status == http.StatusNotFound) {
			writeError(w, http.StatusBadGateway, "The AI service rejected the request. Check GEMINI_API_KEY and GEMINI_MODEL in Backend/.env; the API log has details.")
			return
		}
		writeError(w, http.StatusBadGateway, "The AI service is unavailable. Try again shortly.")
	}
}

// contextWithTimeout derives a context from the request that also ends after d.
func contextWithTimeout(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}
