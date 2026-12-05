package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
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
	s := newService(verifier, owner, make([]byte, 32))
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

// harness builds a Service whose Google verification uses a local key, so tests
// can sign in without talking to Google.
type harness struct {
	s      *Service
	key    *rsa.PrivateKey
	clock  time.Time
	issuer string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{key: key, clock: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), issuer: "https://accounts.google.com"}
	verifier := oidc.NewVerifier(h.issuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}},
		&oidc.Config{ClientID: "app", Now: func() time.Time { return h.clock }})
	h.s = newService(verifier, "owner@example.com", make([]byte, 32))
	h.s.now = func() time.Time { return h.clock }
	return h
}

func (h *harness) googleToken(t *testing.T, email string) string {
	t.Helper()
	tok, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": h.issuer, "sub": "123", "aud": "app",
		"email": email, "email_verified": true, "exp": h.clock.Add(time.Hour).Unix()}).SignedString(h.key)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func (h *harness) login(t *testing.T) tokenResponse {
	t.Helper()
	w := httptest.NewRecorder()
	h.s.Login(w, httptest.NewRequest("POST", "/auth/google", strings.NewReader(`{"credential":"`+h.googleToken(t, "owner@example.com")+`"}`)))
	if w.Code != 200 {
		t.Fatalf("login = %d %s", w.Code, w.Body)
	}
	var resp tokenResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func (h *harness) call(handler http.HandlerFunc, token string) int {
	r := httptest.NewRequest("POST", "/x", nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	handler(w, r)
	return w.Code
}

func (h *harness) protected(token string) int {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	return h.call(h.s.Protect(ok).ServeHTTP, token)
}

func TestTokenLifetimeMatchesWhatClientsAreTold(t *testing.T) {
	h := newHarness(t)
	resp := h.login(t)
	if resp.ExpiresIn != int(AccessTTL.Seconds()) || resp.TokenType != "Bearer" {
		t.Fatalf("response = %+v", resp)
	}
	var c claims
	if _, _, err := jwt.NewParser().ParseUnverified(resp.AccessToken, &c); err != nil {
		t.Fatal(err)
	}
	if got := c.ExpiresAt.Sub(c.IssuedAt.Time); got != AccessTTL {
		t.Fatalf("JWT lifetime = %s, but expires_in says %s", got, AccessTTL)
	}
	if h.protected(resp.AccessToken) != 204 {
		t.Fatal("fresh token rejected")
	}
	h.clock = h.clock.Add(AccessTTL + time.Second)
	if h.protected(resp.AccessToken) != 401 {
		t.Fatal("expired token accepted")
	}
}

func TestRefreshRevokesOldTokenAndCapsSession(t *testing.T) {
	h := newHarness(t)
	token := h.login(t).AccessToken
	start := h.clock

	if h.call(h.s.Refresh, "") != 401 {
		t.Fatal("refresh without a token must fail")
	}

	refreshes := 0
	for {
		h.clock = h.clock.Add(10 * time.Minute)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/auth/refresh", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		h.s.Refresh(w, r)
		if w.Code == 401 {
			break
		}
		if w.Code != 200 || refreshes > 500 {
			t.Fatalf("refresh = %d after %d refreshes", w.Code, refreshes)
		}
		if h.protected(token) != 204 {
			t.Fatal("the previous token must keep working until it expires (other tabs may still use it)")
		}
		var resp tokenResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if remaining := start.Add(MaxSession).Sub(h.clock); time.Duration(resp.ExpiresIn)*time.Second > remaining {
			t.Fatalf("token outlives the session: expires_in=%d, session has %s left", resp.ExpiresIn, remaining)
		}
		token = resp.AccessToken
		refreshes++
	}
	if refreshes < 10 {
		t.Fatalf("only %d refreshes before the session ended; expected it to last about %s", refreshes, MaxSession)
	}
	if h.clock.Sub(start) > MaxSession+10*time.Minute {
		t.Fatalf("session lasted %s, longer than MaxSession", h.clock.Sub(start))
	}
}

func TestLogoutRevokesTheWholeSession(t *testing.T) {
	h := newHarness(t)
	first := h.login(t)
	var refreshed tokenResponse
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/auth/refresh", nil)
	r.Header.Set("Authorization", "Bearer "+first.AccessToken)
	h.s.Refresh(w, r)
	if err := json.Unmarshal(w.Body.Bytes(), &refreshed); err != nil || w.Code != 200 {
		t.Fatalf("refresh = %d %v", w.Code, err)
	}
	other := h.login(t) // a separate sign-in must survive

	if code := h.call(h.s.Logout, refreshed.AccessToken); code != 204 {
		t.Fatalf("logout = %d", code)
	}
	if h.protected(first.AccessToken) != 401 || h.protected(refreshed.AccessToken) != 401 {
		t.Fatal("tokens of the logged-out session still work")
	}
	if h.protected(other.AccessToken) != 204 {
		t.Fatal("logging out one session must not end another")
	}
}

func TestProtectRejectsForgedTokens(t *testing.T) {
	h := newHarness(t)
	valid := h.login(t).AccessToken
	now := h.clock
	sign := func(method jwt.SigningMethod, key any, c claims) string {
		s, err := jwt.NewWithClaims(method, c).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	good := claims{Email: "owner@example.com", SessionStart: jwt.NewNumericDate(now), SessionID: "sess", RegisteredClaims: jwt.RegisteredClaims{
		Issuer: tokenIssuer, Audience: jwt.ClaimStrings{tokenAudience}, Subject: "123", ID: "abc", ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute))}}
	mutate := func(f func(*claims)) claims { c := good; f(&c); return c }

	cases := map[string]string{
		"wrong key":      sign(jwt.SigningMethodHS256, []byte("a-completely-different-32-byte-key"), good),
		"wrong issuer":   sign(jwt.SigningMethodHS256, h.s.key, mutate(func(c *claims) { c.Issuer = "evil" })),
		"wrong audience": sign(jwt.SigningMethodHS256, h.s.key, mutate(func(c *claims) { c.Audience = jwt.ClaimStrings{"other"} })),
		"wrong email":    sign(jwt.SigningMethodHS256, h.s.key, mutate(func(c *claims) { c.Email = "x@example.com" })),
		"no sid":         sign(jwt.SigningMethodHS256, h.s.key, mutate(func(c *claims) { c.SessionID = "" })),
		"no jti":         sign(jwt.SigningMethodHS256, h.s.key, mutate(func(c *claims) { c.ID = "" })),
		"no session":     sign(jwt.SigningMethodHS256, h.s.key, mutate(func(c *claims) { c.SessionStart = nil })),
		"old session":    sign(jwt.SigningMethodHS256, h.s.key, mutate(func(c *claims) { c.SessionStart = jwt.NewNumericDate(now.Add(-MaxSession - time.Hour)) })),
		"alg none":       sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, good),
		"garbage":        "not-a-token",
	}
	if h.protected(sign(jwt.SigningMethodHS256, h.s.key, good)) != 204 {
		t.Fatal("the control token must be accepted")
	}
	for name, token := range cases {
		if code := h.protected(token); code != 401 {
			t.Errorf("%s: got %d, want 401", name, code)
		}
	}
	// The Google ID token itself is not an access token.
	if h.protected(h.googleToken(t, "owner@example.com")) != 401 {
		t.Error("Google ID token accepted as access token")
	}
	_ = valid
}

func TestNilServiceStaysClosed(t *testing.T) {
	var s *Service
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	for name, handler := range map[string]http.Handler{
		"protect": s.Protect(ok), "login": http.HandlerFunc(s.Login),
		"refresh": http.HandlerFunc(s.Refresh), "logout": http.HandlerFunc(s.Logout),
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("POST", "/", nil))
		if w.Code != 503 {
			t.Errorf("%s with no config = %d, want 503", name, w.Code)
		}
	}
}

func TestNewRequiresCompleteConfig(t *testing.T) {
	secret := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if New("id", "owner@example.com", secret) == nil {
		t.Fatal("valid config rejected (Workspace addresses must be allowed)")
	}
	for name, args := range map[string][3]string{
		"no client id":  {"", "owner@example.com", secret},
		"bad email":     {"id", "not-an-email", secret},
		"list of mails": {"id", "a@x.com,b@x.com", secret},
		"short secret":  {"id", "owner@example.com", base64.StdEncoding.EncodeToString(make([]byte, 16))},
		"not base64":    {"id", "owner@example.com", "%%%"},
	} {
		if New(args[0], args[1], args[2]) != nil {
			t.Errorf("%s: config accepted", name)
		}
	}
}
