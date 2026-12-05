package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

func TestExchange(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const issuer = "https://accounts.google.com"
	const owner = "owner@gmail.com"
	verifier := oidc.NewVerifier(issuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "app"})
	s := &Service{verifier, owner, make([]byte, 32)}
	for _, tc := range []struct {
		email, aud string
		verified   bool
		want       int
	}{{owner, "app", true, 200}, {owner, "other", true, 401}, {owner, "app", false, 403}, {"other@gmail.com", "app", true, 403}} {
		id, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": issuer, "sub": "123", "aud": tc.aud, "email": tc.email, "email_verified": tc.verified, "exp": time.Now().Add(time.Hour).Unix()}).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		s.Login(w, httptest.NewRequest("POST", "/auth/google", strings.NewReader(`{"credential":"`+id+`"}`)))
		if w.Code != tc.want {
			t.Fatalf("exchange %d want %d", w.Code, tc.want)
		}
		if tc.want != 200 {
			continue
		}
		var result struct {
			Access string `json:"access_token"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		protected := s.Protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
		for token, want := range map[string]int{result.Access: 204, "": 401, result.Access + "x": 401, id: 401} {
			r := httptest.NewRequest("GET", "/habtrack/tasks", nil)
			r.Header.Set("Authorization", "Bearer "+token)
			out := httptest.NewRecorder()
			protected.ServeHTTP(out, r)
			if out.Code != want {
				t.Fatalf("protected %d want %d", out.Code, want)
			}
		}
	}
}
