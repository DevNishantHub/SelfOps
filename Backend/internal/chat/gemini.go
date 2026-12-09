package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// This file is a small client for Google's Gemini REST API (generateContent),
// limited to what the chat agent needs: a system prompt, a conversation, and
// function calling.
//
// The API key is sent in the x-goog-api-key header, never in the URL, so it
// cannot end up in logs or error messages.

const (
	defaultBaseURL  = "https://generativelanguage.googleapis.com/v1beta"
	maxResponseSize = 2 << 20 // bytes read from one Gemini response
)

// ErrBusy means Gemini refused the request because a rate limit or quota was
// reached. The free tier allows only a few requests per minute.
var ErrBusy = errors.New("the AI service is busy right now")

// Content is one turn of the conversation. Parts are kept as raw JSON so that
// everything the model sent (including "thoughtSignature" fields, which Gemini
// 3 models require to be sent back unchanged) is replayed exactly.
type Content struct {
	Role  string            `json:"role,omitempty"`
	Parts []json.RawMessage `json:"parts"`
}

// textPart builds {"text": s}.
func textPart(s string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"text": s})
	return b
}

// functionResponsePart builds the part that hands a tool result back to the model.
func functionResponsePart(name string, result map[string]any) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"functionResponse": map[string]any{"name": name, "response": result},
	})
	return b
}

// functionCall is a tool call requested by the model.
type functionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

// partView is the part of a raw part that the agent needs to look at.
type partView struct {
	Text         string        `json:"text"`
	Thought      bool          `json:"thought"`
	FunctionCall *functionCall `json:"functionCall"`
}

// view decodes a raw part for inspection (the raw bytes stay untouched).
func view(raw json.RawMessage) partView {
	var v partView
	_ = json.Unmarshal(raw, &v)
	return v
}

// functionDecl describes one tool the model may call. Parameters is an
// OpenAPI-style JSON schema object.
type functionDecl struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type toolSet struct {
	FunctionDeclarations []functionDecl `json:"functionDeclarations"`
}

type generationConfig struct {
	Temperature     float64 `json:"temperature"`
	MaxOutputTokens int     `json:"maxOutputTokens"`
}

type request struct {
	SystemInstruction *Content         `json:"systemInstruction,omitempty"`
	Contents          []Content        `json:"contents"`
	Tools             []toolSet        `json:"tools,omitempty"`
	GenerationConfig  generationConfig `json:"generationConfig"`
}

type candidate struct {
	Content      Content `json:"content"`
	FinishReason string  `json:"finishReason"`
}

type response struct {
	Candidates     []candidate `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

// Client talks to the Gemini API.
type Client struct {
	APIKey  string
	Model   string       // e.g. "gemini-3.5-flash-lite"
	BaseURL string       // empty means Google's production endpoint (tests point it elsewhere)
	HTTP    *http.Client // nil means a client with a 25 second timeout
	// RPM caps Gemini calls per minute (0 = no cap). One chat message can need
	// several calls, so this protects the free-tier quota better than counting
	// chat messages. Over the cap, generate fails fast with ErrBusy.
	RPM int

	mu    sync.Mutex
	calls []time.Time
}

// allow records one call and reports whether it is within the RPM cap.
func (c *Client) allow() bool {
	if c.RPM <= 0 {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cutoff := time.Now().Add(-time.Minute)
	recent := c.calls[:0]
	for _, t := range c.calls {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= c.RPM {
		c.calls = recent
		return false
	}
	c.calls = append(recent, time.Now())
	return true
}

// generate sends one request and returns the model's answer.
func (c *Client) generate(ctx context.Context, req request) (*response, error) {
	if !c.allow() {
		return nil, ErrBusy
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = defaultBaseURL
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		base+"/models/"+c.Model+":generateContent", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", c.APIKey)

	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second}
	}
	res, err := client.Do(httpReq)
	if err != nil {
		// err can include the URL but never the key (it is in a header).
		return nil, fmt.Errorf("gemini request failed: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize))
	if err != nil {
		return nil, fmt.Errorf("reading gemini response: %w", err)
	}

	var out response
	if jsonErr := json.Unmarshal(raw, &out); jsonErr != nil && res.StatusCode == http.StatusOK {
		return nil, errors.New("gemini sent an unreadable response")
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, ErrBusy
	}
	if res.StatusCode != http.StatusOK {
		msg := "no details"
		if out.Error != nil {
			msg = out.Error.Status + ": " + out.Error.Message
		}
		return nil, &APIError{Status: res.StatusCode, Message: msg}
	}
	return &out, nil
}

// APIError is a non-success answer from Gemini (bad key, unknown model...).
// Its message is written for the server log, not for the end user.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("gemini returned HTTP %d (%s)", e.Status, e.Message)
}
