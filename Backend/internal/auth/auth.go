package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

type Service struct {
	verifier *oidc.IDTokenVerifier
	owner    string
	key      []byte
}

func New(clientID, owner, secret string) *Service {
	key, err := base64.StdEncoding.DecodeString(secret)
	owner = strings.ToLower(strings.TrimSpace(owner))
	if strings.TrimSpace(clientID) == "" || !strings.HasSuffix(owner, "@gmail.com") || err != nil || len(key) != 32 {
		return nil
	}
	ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: 8 * time.Second})
	keys := oidc.NewRemoteKeySet(ctx, "https://www.googleapis.com/oauth2/v3/certs")
	return &Service{oidc.NewVerifier("https://accounts.google.com", keys, &oidc.Config{ClientID: clientID, SupportedSigningAlgs: []string{"RS256"}}), owner, key}
}

type claims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

func (s *Service) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s == nil {
		http.Error(w, "authentication unavailable", 503)
		return
	}
	var body struct {
		Credential string `json:"credential"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	if dec.Decode(&body) != nil || body.Credential == "" || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "expected Google credential", 400)
		return
	}
	id, err := s.verifier.Verify(r.Context(), body.Credential)
	if err != nil || id.Subject == "" || len(id.Audience) != 1 {
		http.Error(w, "invalid Google credential", 401)
		return
	}
	var profile struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if id.Claims(&profile) != nil || !profile.Verified || !strings.EqualFold(profile.Email, s.owner) {
		http.Error(w, "account denied", 403)
		return
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{s.owner, jwt.RegisteredClaims{Issuer: "selfops", Audience: jwt.ClaimStrings{"selfops-api"}, Subject: id.Subject, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(15 * time.Minute))}})
	signed, err := token.SignedString(s.key)
	if err != nil {
		http.Error(w, "authentication unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"access_token": signed, "token_type": "Bearer", "expires_in": 900})
}

func (s *Service) Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if s == nil {
			http.Error(w, "authentication unavailable", 503)
			return
		}
		scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		var c claims
		if strings.EqualFold(scheme, "Bearer") && len(raw) <= 4096 {
			_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return s.key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("selfops"), jwt.WithAudience("selfops-api"))
			if err == nil && c.Subject != "" && c.Email == s.owner {
				next.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "authentication required", 401)
	})
}
