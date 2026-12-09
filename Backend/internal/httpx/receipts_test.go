package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type memReceipts struct {
	mu   sync.Mutex
	rows map[string]*memRow
}
type memRow struct {
	fp     []byte
	status int
	body   []byte
}

func newMem() *memReceipts { return &memReceipts{rows: map[string]*memRow{}} }
func (m *memReceipts) claim(_ context.Context, k string, fp []byte) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rows[k]; ok {
		return false, nil
	}
	m.rows[k] = &memRow{fp: fp}
	return true, nil
}
func (m *memReceipts) lookup(_ context.Context, k string) ([]byte, int, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[k]
	return r.fp, r.status, r.body, nil
}
func (m *memReceipts) finish(_ context.Context, k string, s int, b []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[k].status, m.rows[k].body = s, append([]byte{}, b...)
	return nil
}
func (m *memReceipts) release(_ context.Context, k string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rows, k)
	return nil
}
func (m *memReceipts) sweep(context.Context) error { return nil }

func post(h http.Handler, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/x", strings.NewReader(body))
	req.Header.Set("Idempotency-Key", key)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestOnceReplaysSuccessWithoutRunningTwice(t *testing.T) {
	runs := 0
	h := onceWith(newMem(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		runs++
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":1}`))
	}), false)
	a, b := post(h, "k1", "{}"), post(h, "k1", "{}")
	if runs != 1 || a.Code != 201 || b.Code != 201 || b.Body.String() != `{"id":1}` {
		t.Fatalf("runs=%d a=%d b=%d %q", runs, a.Code, b.Code, b.Body.String())
	}
	if c := post(h, "k1", `{"different":true}`); c.Code != 409 {
		t.Fatalf("changed body under same key: %d", c.Code)
	}
}

func TestOnceAllowsRetryAfterClientError(t *testing.T) {
	runs := 0
	h := onceWith(newMem(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		runs++
		if runs == 1 {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(200)
	}), false)
	if post(h, "k", "{}").Code != 400 {
		t.Fatal("first attempt should fail")
	}
	if got := post(h, "k", "{}").Code; got != 200 || runs != 2 {
		t.Fatalf("retry got %d after %d runs", got, runs)
	}
}

func TestOnceKeepsClaimAfterServerErrorOrPanic(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(http.ResponseWriter)
	}{
		{"500", func(w http.ResponseWriter) { w.WriteHeader(500) }},
		{"504", func(w http.ResponseWriter) { w.WriteHeader(504) }},
		{"panic", func(http.ResponseWriter) { panic("boom") }},
	} {
		runs := 0
		h := onceWith(newMem(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			runs++
			tc.fail(w)
		}), false)
		func() {
			defer func() { _ = recover() }()
			post(h, "k", "{}")
		}()
		if got := post(h, "k", "{}"); got.Code != 409 || runs != 1 {
			t.Fatalf("%s: retry got %d after %d runs; the outcome is unknown so it must not run again", tc.name, got.Code, runs)
		}
		func() {
			defer func() { _ = recover() }()
			post(h, "k-new", "{}")
		}()
		if runs != 2 {
			t.Fatalf("%s: a new key must be allowed to run (runs %d)", tc.name, runs)
		}
	}
}

func TestOnceRetryableReleasesServerErrorsButKeepsPanics(t *testing.T) {
	runs := 0
	h := onceWith(newMem(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		runs++
		if runs == 1 {
			w.WriteHeader(502)
			return
		}
		if runs == 2 {
			panic("boom")
		}
		w.WriteHeader(200)
	}), true)
	if post(h, "k", "{}").Code != 502 {
		t.Fatal("first attempt should fail")
	}
	func() {
		defer func() { _ = recover() }()
		post(h, "k", "{}") // retry is allowed after the 502, then panics
	}()
	if got := post(h, "k", "{}").Code; got != 409 || runs != 2 {
		t.Fatalf("after a panic the claim must stay: got %d, runs %d", got, runs)
	}
}

func TestOnceKeepsAbandonedClaim(t *testing.T) {
	store := newMem()
	_, _ = store.claim(context.Background(), "gone", []byte("whatever")) // a process died mid-request
	h := onceWith(store, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("must not dispatch") }), false)
	if got := post(h, "gone", "{}").Code; got != 409 {
		t.Fatalf("got %d", got)
	}
}

func TestOnceRejectsBadKeysAndSkipsGET(t *testing.T) {
	h := onceWith(newMem(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }), false)
	if post(h, "bad key!", "{}").Code != 400 {
		t.Fatal("bad key accepted")
	}
	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Set("Idempotency-Key", "k")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 204 {
		t.Fatal("GET should pass straight through")
	}
}
