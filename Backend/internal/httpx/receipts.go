package httpx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/userctx"
)

const (
	maxReceiptBody  = 256 << 10
	payloadLifetime = 24 * time.Hour     // stored responses are replayed for this long
	tombstoneLife   = 7 * 24 * time.Hour // after this a key is forgotten completely
	sweepEvery      = time.Minute        // housekeeping runs at most this often
	receiptFinishIn = 5 * time.Second    // time allowed to record an outcome
)

// receiptStore is the storage Once needs. The SQL version is below; tests use
// an in-memory one.
type receiptStore interface {
	// claim reserves key for fingerprint fp and reports whether this call won it.
	claim(ctx context.Context, key string, fp []byte) (bool, error)
	// lookup returns what is stored for key. status is 0 while the first
	// request is still running (or was abandoned) and body is nil once expired.
	lookup(ctx context.Context, key string) (fp []byte, status int, body []byte, err error)
	// finish records the outcome of a request that succeeded.
	finish(ctx context.Context, key string, status int, body []byte) error
	// release forgets key so the same request may be sent again.
	release(ctx context.Context, key string) error
	// sweep drops expired payloads and old keys.
	sweep(ctx context.Context) error
}

type sqlReceipts struct {
	db        *sql.DB
	lastSweep atomic.Int64 // unix nanoseconds
}

func (s *sqlReceipts) claim(ctx context.Context, key string, fp []byte) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO request_receipts(request_key,fingerprint) VALUES($1,$2) ON CONFLICT DO NOTHING`, key, fp)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *sqlReceipts) lookup(ctx context.Context, key string) ([]byte, int, []byte, error) {
	var fp, body []byte
	var status sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT fingerprint,status,response FROM request_receipts WHERE request_key=$1`, key).Scan(&fp, &status, &body)
	return fp, int(status.Int64), body, err
}

func (s *sqlReceipts) finish(ctx context.Context, key string, status int, body []byte) error {
	_, err := s.db.ExecContext(ctx, `UPDATE request_receipts SET status=$2,response=$3 WHERE request_key=$1`, key, status, body)
	return err
}

func (s *sqlReceipts) release(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM request_receipts WHERE request_key=$1`, key)
	return err
}

// sweep is throttled: the old code ran an UPDATE on every keyed request.
func (s *sqlReceipts) sweep(ctx context.Context) error {
	now := time.Now().UnixNano()
	last := s.lastSweep.Load()
	if now-last < int64(sweepEvery) || !s.lastSweep.CompareAndSwap(last, now) {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM request_receipts WHERE created_at < now()-make_interval(secs => $1)`, tombstoneLife.Seconds()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE request_receipts SET response=NULL WHERE response IS NOT NULL AND created_at < now()-make_interval(secs => $1)`, payloadLifetime.Seconds())
	return err
}

// Buffer only the JSON response. Deadline changes still reach the server.
type receiptBuffer struct {
	body       bytes.Buffer
	header     http.Header
	status     int
	underlying http.ResponseWriter
}

func (b *receiptBuffer) Header() http.Header { return b.header }
func (b *receiptBuffer) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}
func (b *receiptBuffer) Write(data []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	return b.body.Write(data)
}
func (b *receiptBuffer) Unwrap() http.ResponseWriter { return b.underlying }

var receiptKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

// Once makes a write with an Idempotency-Key header safe to send twice.
//
//   - The first request with a key runs. If it succeeds (status below 400) its
//     response is stored and replayed for later requests with the same key and
//     body.
//   - A client error (4xx) means the handler refused the request before
//     writing, so the key is released and the client can fix it and retry.
//   - A server error (5xx), a panic, or a crash leaves the outcome unknown (a
//     commit can succeed and the response still fail). The key then stays
//     claimed and later requests answer 409 until it expires, so a blind retry
//     can never write twice. The client must tell the user to check their
//     records and then send the request again under a new key.
//
// Only the status and JSON body are replayed. Write handlers set no other
// headers (X-Total-Count belongs to GET lists, which Once never touches).
func Once(db *sql.DB, next http.Handler) http.Handler {
	return onceWith(&sqlReceipts{db: db}, next, false)
}

// OnceRetryable is Once for handlers whose server errors are known to have
// saved nothing (the chat endpoint reports partial work inside a 200 reply). A
// 5xx releases the key so the same request can be retried. A panic still keeps
// the claim.
func OnceRetryable(db *sql.DB, next http.Handler) http.Handler {
	return onceWith(&sqlReceipts{db: db}, next, true)
}

func onceWith(store receiptStore, next http.Handler, releaseServerErrors bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		if key == "" || r.Method == http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}
		fail := func(code int, msg string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		if !receiptKey.MatchString(key) {
			fail(http.StatusBadRequest, "Invalid request key.")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxReceiptBody))
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				fail(http.StatusRequestEntityTooLarge, "Request body is too large.")
				return
			}
			fail(http.StatusBadRequest, "Invalid request body.")
			return
		}
		// Keys belong to the signed-in user: someone else sending the same key
		// neither collides with it nor gets its saved response.
		if uid, err := userctx.ID(r.Context()); err == nil {
			key = userctx.KeyPrefix(uid) + key
		}
		digest := sha256.Sum256(append([]byte(r.Method+" "+r.URL.RequestURI()+"\n"), data...))
		ctx := r.Context()
		if err := store.sweep(ctx); err != nil {
			fail(http.StatusServiceUnavailable, "Request tracking unavailable.")
			return
		}
		won, err := store.claim(ctx, key, digest[:])
		if err != nil {
			fail(http.StatusServiceUnavailable, "Request tracking unavailable.")
			return
		}
		if !won {
			hash, status, body, err := store.lookup(ctx, key)
			if err != nil || !bytes.Equal(hash, digest[:]) || status == 0 || body == nil {
				fail(http.StatusConflict, "This request was already submitted. Check your records before starting another.")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(status)
			_, _ = w.Write(body)
			return
		}

		// From here on this call owns the claim. A panic leaves the outcome
		// unknown, so the claim is kept (later requests answer 409).
		r.Body = io.NopCloser(bytes.NewReader(data))
		buffer := &receiptBuffer{header: make(http.Header), underlying: w}
		next.ServeHTTP(buffer, r)
		buffer.WriteHeader(http.StatusOK)

		finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), receiptFinishIn)
		defer cancel()
		switch {
		case buffer.status < 400:
			err = store.finish(finish, key, buffer.status, buffer.body.Bytes())
		case buffer.status < 500 || releaseServerErrors:
			err = store.release(finish, key)
		default:
			// Unknown outcome: keep the claim (no stored response).
		}
		if err != nil {
			// The write may have happened but could not be recorded. The claim
			// stays (finish failed) or was never needed (release failed), so a
			// retry cannot silently double-write.
			fail(http.StatusServiceUnavailable, "Unable to confirm this request. Check your records.")
			return
		}
		for k, v := range buffer.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(buffer.status)
		_, _ = w.Write(buffer.body.Bytes())
	})
}
