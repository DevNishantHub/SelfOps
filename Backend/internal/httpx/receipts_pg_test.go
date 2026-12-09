package httpx

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

// Runs the real receipt store against PostgreSQL in a throw-away schema.
func TestReceiptsWithPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("selfops_receipts_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP SCHEMA " + schema + " CASCADE")
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	if err := database.Migrate(ctx, db, migrations.Files); err != nil {
		t.Fatal(err)
	}

	runs := 0
	status := 201
	handler := func(w http.ResponseWriter, _ *http.Request) {
		runs++
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"id":1}`))
	}
	strict := Once(db, http.HandlerFunc(handler))
	retryable := OnceRetryable(db, http.HandlerFunc(handler))

	// Success is stored and replayed without running again.
	if a, b := post(strict, "ok", "{}"), post(strict, "ok", "{}"); runs != 1 || a.Code != 201 || b.Code != 201 || b.Body.String() != `{"id":1}` {
		t.Fatalf("replay: runs=%d %d %d", runs, a.Code, b.Code)
	}
	// 4xx releases the key; 5xx keeps it (outcome unknown).
	runs, status = 0, 422
	post(strict, "bad", "{}")
	post(strict, "bad", "{}")
	if runs != 2 {
		t.Fatalf("4xx should allow retry, runs=%d", runs)
	}
	runs, status = 0, 500
	post(strict, "boom", "{}")
	if got := post(strict, "boom", "{}"); runs != 1 || got.Code != 409 {
		t.Fatalf("5xx must keep the claim: runs=%d code=%d", runs, got.Code)
	}
	// The retryable variant releases 5xx.
	runs, status = 0, 502
	post(retryable, "gw", "{}")
	post(retryable, "gw", "{}")
	if runs != 2 {
		t.Fatalf("retryable should rerun after 502, runs=%d", runs)
	}

	// Sweep: payloads expire after 24h, keys vanish after 7 days.
	if _, err := db.Exec(`UPDATE request_receipts SET created_at = now() - interval '2 days' WHERE request_key = 'ok'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE request_receipts SET created_at = now() - interval '8 days' WHERE request_key = 'boom'`); err != nil {
		t.Fatal(err)
	}
	store := &sqlReceipts{db: db}
	if err := store.sweep(ctx); err != nil {
		t.Fatal(err)
	}
	var gone int
	_ = db.QueryRow(`SELECT count(*) FROM request_receipts WHERE request_key = 'boom'`).Scan(&gone)
	var body []byte
	_ = db.QueryRow(`SELECT response FROM request_receipts WHERE request_key = 'ok'`).Scan(&body)
	if gone != 0 || body != nil {
		t.Fatalf("sweep: boom rows=%d, ok payload=%q", gone, body)
	}
	runs, status = 0, 201
	if got := post(strict, "ok", "{}"); got.Code != 409 || runs != 0 {
		t.Fatalf("expired payload must answer 409, not rerun: code=%d runs=%d", got.Code, runs)
	}
}
