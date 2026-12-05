// Package auth implements single-owner sign-in. A Google ID token is exchanged
// for a short-lived SelfOps access token (HS256 JWT). The token can be renewed
// with Refresh until the session reaches MaxSession, and Logout revokes the
// whole session (every token issued for it).
package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

const (
	// AccessTTL is how long one access token is valid. Clients renew it with
	// POST /auth/refresh before it runs out.
	AccessTTL = 15 * time.Minute
	// MaxSession is the longest a sign-in can be kept alive by refreshing.
	// After that the owner has to sign in with Google again.
	MaxSession = 12 * time.Hour

	tokenIssuer   = "selfops"
	tokenAudience = "selfops-api"

	googleIssuer = "https://accounts.google.com"
	googleCerts  = "https://www.googleapis.com/oauth2/v3/certs"

	maxCredentialBody = 16 << 10 // bytes accepted by POST /auth/google
	maxTokenLen       = 4096     // longest Authorization token we will parse
)

// Service signs the owner in and protects routes.
type Service struct {
	verifier *oidc.IDTokenVerifier
	owner    string // lower-case email address allowed to sign in
	key      []byte // 32-byte HMAC key
	now      func() time.Time
	revoked  *denylist
}

// New returns nil when the configuration is incomplete, which keeps every
// protected route closed. owner is the exact email address of the single user,
// secret is 32 random bytes in standard Base64.
func New(clientID, owner, secret string) *Service {
	key, err := base64.StdEncoding.DecodeString(secret)
	owner = strings.ToLower(strings.TrimSpace(owner))
	if strings.TrimSpace(clientID) == "" || !validEmail(owner) || err != nil || len(key) != 32 {
		return nil
	}
	ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: 8 * time.Second})
	keys := oidc.NewRemoteKeySet(ctx, googleCerts)
	verifier := oidc.NewVerifier(googleIssuer, keys, &oidc.Config{
		ClientID:             clientID,
		SupportedSigningAlgs: []string{"RS256"},
	})
	return newService(verifier, owner, key)
}

func newService(verifier *oidc.IDTokenVerifier, owner string, key []byte) *Service {
	return &Service{verifier: verifier, owner: owner, key: key, now: time.Now, revoked: newDenylist()}
}

// validEmail is a deliberately simple check: one @, something on both sides,
// a dot in the domain, and no spaces or list separators. Google verifies the
// real address at sign-in.
func validEmail(s string) bool {
	local, domain, ok := strings.Cut(s, "@")
	return ok && local != "" && strings.Contains(domain, ".") &&
		!strings.Contains(domain, "@") && !strings.ContainsAny(s, " ,;<>")
}

// claims is the payload of a SelfOps access token.
type claims struct {
	Email        string           `json:"email"`
	SessionStart *jwt.NumericDate `json:"sst"` // when the Google sign-in happened
	SessionID    string           `json:"sid"` // same for every token of one sign-in
	jwt.RegisteredClaims
}

// tokenResponse is returned by /auth/google and /auth/refresh.
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"` // seconds
}

var errSessionOver = errors.New("session has reached its maximum length")

// issue signs a token for a session that began at start. Its lifetime is
// AccessTTL, shortened so it never outlives the session.
func (s *Service) issue(subject, sessionID string, start time.Time) (tokenResponse, error) {
	now := s.now()
	exp := now.Add(AccessTTL)
	if end := start.Add(MaxSession); exp.After(end) {
		exp = end
	}
	if !exp.After(now) {
		return tokenResponse{}, errSessionOver
	}
	tokenID, err := randomID()
	if err != nil {
		return tokenResponse{}, err
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Email:        s.owner,
		SessionStart: jwt.NewNumericDate(start),
		SessionID:    sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Audience:  jwt.ClaimStrings{tokenAudience},
			Subject:   subject,
			ID:        tokenID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	})
	signed, err := token.SignedString(s.key)
	if err != nil {
		return tokenResponse{}, err
	}
	return tokenResponse{AccessToken: signed, TokenType: "Bearer", ExpiresIn: int(exp.Sub(now).Seconds())}, nil
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func writeToken(w http.ResponseWriter, t tokenResponse) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(t); err != nil {
		log.Printf("auth: write token response: %v", err)
	}
}

// Login handles POST /auth/google: it checks a Google ID token and, for the
// owner's verified account, returns an access token.
func (s *Service) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s == nil {
		http.Error(w, "authentication unavailable", http.StatusServiceUnavailable)
		return
	}
	var body struct {
		Credential string `json:"credential"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCredentialBody))
	if dec.Decode(&body) != nil || body.Credential == "" || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "expected Google credential", http.StatusBadRequest)
		return
	}
	id, err := s.verifier.Verify(r.Context(), body.Credential)
	if err != nil || id.Subject == "" || len(id.Audience) != 1 {
		log.Printf("auth: rejected sign-in: invalid Google credential req=%s", w.Header().Get("X-Request-ID"))
		http.Error(w, "invalid Google credential", http.StatusUnauthorized)
		return
	}
	var profile struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if id.Claims(&profile) != nil || !profile.Verified || !strings.EqualFold(profile.Email, s.owner) {
		log.Printf("auth: rejected sign-in: account is not the owner req=%s", w.Header().Get("X-Request-ID"))
		http.Error(w, "account denied", http.StatusForbidden)
		return
	}
	sessionID, err := randomID()
	var resp tokenResponse
	if err == nil {
		resp, err = s.issue(id.Subject, sessionID, s.now())
	}
	if err != nil {
		log.Printf("auth: could not issue token: %v", err)
		http.Error(w, "authentication unavailable", http.StatusInternalServerError)
		return
	}
	writeToken(w, resp)
}

// authenticate checks the Bearer token on r and returns its claims.
func (s *Service) authenticate(r *http.Request) (*claims, bool) {
	scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || raw == "" || len(raw) > maxTokenLen {
		return nil, false
	}
	var c claims
	_, err := jwt.ParseWithClaims(raw, &c,
		func(*jwt.Token) (any, error) { return s.key, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
		jwt.WithTimeFunc(s.now),
	)
	now := s.now()
	if err != nil || c.Subject == "" || c.ID == "" || c.SessionID == "" || c.Email != s.owner ||
		c.SessionStart == nil || !c.SessionStart.Add(MaxSession).After(now) ||
		s.revoked.has(c.SessionID, now) {
		return nil, false
	}
	return &c, true
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, "authentication required", http.StatusUnauthorized)
}

// Protect only lets requests with a valid access token through.
func (s *Service) Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if s == nil {
			http.Error(w, "authentication unavailable", http.StatusServiceUnavailable)
			return
		}
		if _, ok := s.authenticate(r); !ok {
			unauthorized(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Refresh handles POST /auth/refresh: it swaps a still-valid access token for a
// new one without another Google sign-in, until the session reaches MaxSession.
// The old token simply runs out on its own (at most AccessTTL later), so two
// tabs that share a session do not sign each other out.
func (s *Service) Refresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s == nil {
		http.Error(w, "authentication unavailable", http.StatusServiceUnavailable)
		return
	}
	c, ok := s.authenticate(r)
	if !ok {
		unauthorized(w)
		return
	}
	resp, err := s.issue(c.Subject, c.SessionID, c.SessionStart.Time)
	if err != nil {
		unauthorized(w) // session is over: sign in with Google again
		return
	}
	writeToken(w, resp)
}

// Logout handles POST /auth/logout: it revokes the whole session, so no token
// issued for it works any more.
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s == nil {
		http.Error(w, "authentication unavailable", http.StatusServiceUnavailable)
		return
	}
	c, ok := s.authenticate(r)
	if !ok {
		unauthorized(w)
		return
	}
	s.revoked.add(c.SessionID, c.SessionStart.Add(MaxSession), s.now())
	w.WriteHeader(http.StatusNoContent)
}

// denylist remembers revoked session IDs until their sessions would have ended.
type denylist struct {
	mu  sync.Mutex
	ids map[string]time.Time
}

func newDenylist() *denylist { return &denylist{ids: map[string]time.Time{}} }

func (d *denylist) add(id string, until, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for k, v := range d.ids { // drop entries that can no longer matter
		if v.Before(now) {
			delete(d.ids, k)
		}
	}
	d.ids[id] = until
}

func (d *denylist) has(id string, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	until, ok := d.ids[id]
	return ok && !until.Before(now)
}
