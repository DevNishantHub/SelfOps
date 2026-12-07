package httpx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"

	"regexp"
	"time"
)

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

// Once claims an authenticated single-owner write before dispatch. An abandoned
// claim has an unknown outcome and must never dispatch a second time.
func Once(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		if key == "" || r.Method == "GET" {
			next.ServeHTTP(w, r)
			return
		}
		fail := func(code int, msg string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		if !receiptKey.MatchString(key) {
			fail(400, "Invalid request key.")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
		if err != nil {
			fail(400, "Invalid request body.")
			return
		}
		digest := sha256.Sum256(append([]byte(r.Method+" "+r.URL.RequestURI()+"\n"), data...))
		ctx := r.Context()
		_, err = db.ExecContext(ctx, `UPDATE request_receipts SET response=NULL WHERE response IS NOT NULL AND created_at < now()-interval '24 hours'`)
		if err != nil {
			fail(503, "Request tracking unavailable.")
			return
		}
		res, err := db.ExecContext(ctx, `INSERT INTO request_receipts(request_key,fingerprint) VALUES($1,$2) ON CONFLICT DO NOTHING`, key, digest[:])
		if err != nil {
			fail(503, "Request tracking unavailable.")
			return
		}
		n, err := res.RowsAffected()
		if err != nil {
			fail(503, "Request tracking unavailable.")
			return
		}
		if n == 0 {
			var hash, body []byte
			var status sql.NullInt64
			err = db.QueryRowContext(ctx, `SELECT fingerprint,status,response FROM request_receipts WHERE request_key=$1`, key).Scan(&hash, &status, &body)
			if err != nil || !bytes.Equal(hash, digest[:]) || !status.Valid || body == nil {
				fail(409, "This request was already submitted. Check your records before starting another.")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(int(status.Int64))
			_, _ = w.Write(body)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		buffer := &receiptBuffer{header: make(http.Header), underlying: w}
		next.ServeHTTP(buffer, r)
		buffer.WriteHeader(http.StatusOK)
		finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if buffer.status >= 400 && buffer.status < 500 {
			_, err = db.ExecContext(finish, `DELETE FROM request_receipts WHERE request_key=$1`, key)
		} else {
			_, err = db.ExecContext(finish, `UPDATE request_receipts SET status=$2,response=$3 WHERE request_key=$1`, key, buffer.status, buffer.body.Bytes())
		}
		if err != nil {
			fail(503, "Unable to confirm this request. Check your records.")
			return
		}
		for k, v := range buffer.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(buffer.status)
		_, _ = w.Write(buffer.body.Bytes())
	})
}
