package habtrack

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"crypto/rand"
	"encoding/hex"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

// newTestServer starts the full HabTrack API against a real PostgreSQL.
// Set TEST_DATABASE_URL to run these tests; they are skipped otherwise.
// Each test owns a fresh schema.
func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	NewHandler(newTestStore(t)).Register(mux)
	return mux
}

func newTestStore(t *testing.T) *PostgresStore {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL tests")
	}
	admin, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	schema := "selfops_test_" + hex.EncodeToString(suffix[:])
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	if err := database.Migrate(ctx, db, migrations.Files); err != nil {
		t.Fatal(err)
	}
	return NewPostgresStore(db)
}

// call sends one request to the API and returns the status and decoded JSON body.
func call(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var out map[string]any
	if rec.Body.Len() > 0 && strings.HasPrefix(rec.Body.String(), "{") {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("bad JSON %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

// callList is like call, for endpoints that return a JSON array.
func callList(t *testing.T, h http.Handler, path string) []map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	if rec.Code != 200 {
		t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body)
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTaskLifecycle(t *testing.T) {
	h := newTestServer(t)
	deadline := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)

	// Category first, then a task that uses it.
	code, cat := call(t, h, "POST", "/habtrack/categories", `{"name":"Health","color":"#FF0000"}`)
	if code != 201 {
		t.Fatalf("create category = %d %v", code, cat)
	}
	code, _ = call(t, h, "POST", "/habtrack/categories", `{"name":"health"}`)
	if code != 409 {
		t.Fatalf("duplicate category name (case-insensitive) = %d, want 409", code)
	}

	code, task := call(t, h, "POST", "/habtrack/tasks",
		`{"title":"Run 5km","type":"daily","category_id":1,"deadline":"`+deadline+`"}`)
	if code != 201 || task["status"] != "pending" || task["category_name"] != "Health" || task["created_at"] == nil {
		t.Fatalf("create task = %d %v", code, task)
	}

	// Status shortcut stamps completed_at.
	code, task = call(t, h, "PATCH", "/habtrack/tasks/1/status", `{"status":"done"}`)
	if code != 200 || task["completed_at"] == nil {
		t.Fatalf("mark done = %d %v", code, task)
	}
	code, task = call(t, h, "PATCH", "/habtrack/tasks/1/status", `{"status":"stalled"}`)
	if code != 200 || task["completed_at"] != nil {
		t.Fatalf("leave done = %d %v", code, task)
	}

	// Partial edit: null removes the category, other fields stay.
	code, task = call(t, h, "PATCH", "/habtrack/tasks/1", `{"category_id":null}`)
	if code != 200 || task["category_id"] != nil || task["title"] != "Run 5km" {
		t.Fatalf("clear category = %d %v", code, task)
	}

	// Unknown category and unknown field are rejected.
	if code, _ = call(t, h, "PATCH", "/habtrack/tasks/1", `{"category_id":999}`); code != 400 {
		t.Fatalf("unknown category = %d, want 400", code)
	}
	if code, _ = call(t, h, "PATCH", "/habtrack/tasks/1", `{"titel":"x"}`); code != 400 {
		t.Fatalf("typo field = %d, want 400", code)
	}

	if code, _ = call(t, h, "GET", "/habtrack/tasks/99", ""); code != 404 {
		t.Fatalf("missing task = %d, want 404", code)
	}
	if code, _ = call(t, h, "GET", "/habtrack/tasks/abc", ""); code != 400 {
		t.Fatalf("bad id = %d, want 400", code)
	}

	if code, _ = call(t, h, "DELETE", "/habtrack/tasks/1", ""); code != 204 {
		t.Fatalf("delete = %d, want 204", code)
	}
	if code, _ = call(t, h, "DELETE", "/habtrack/tasks/1", ""); code != 404 {
		t.Fatalf("delete twice = %d, want 404", code)
	}
}

func TestListFiltersAndSummary(t *testing.T) {
	h := newTestServer(t)
	soon := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	later := time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339)

	call(t, h, "POST", "/habtrack/categories", `{"name":"Work"}`)
	call(t, h, "POST", "/habtrack/tasks", `{"title":"Stand-up","type":"daily","category_id":1,"deadline":"`+soon+`"}`)
	call(t, h, "POST", "/habtrack/tasks", `{"title":"Report","type":"weekly","status":"started"}`)
	call(t, h, "POST", "/habtrack/tasks", `{"title":"Thesis","type":"long_term","deadline":"`+later+`"}`)

	if n := len(callList(t, h, "/habtrack/tasks")); n != 3 {
		t.Fatalf("all tasks = %d, want 3", n)
	}
	// Nearest deadline first, no deadline last.
	all := callList(t, h, "/habtrack/tasks")
	if all[0]["title"] != "Stand-up" || all[2]["title"] != "Report" {
		t.Fatalf("bad order: %v", all)
	}
	if n := len(callList(t, h, "/habtrack/tasks?type=weekly")); n != 1 {
		t.Fatalf("type filter = %d, want 1", n)
	}
	if n := len(callList(t, h, "/habtrack/tasks?status=started")); n != 1 {
		t.Fatalf("status filter = %d, want 1", n)
	}
	if n := len(callList(t, h, "/habtrack/tasks?category_id=1")); n != 1 {
		t.Fatalf("category filter = %d, want 1", n)
	}
	if n := len(callList(t, h, "/habtrack/tasks?uncategorized=true")); n != 2 {
		t.Fatalf("uncategorized = %d, want 2", n)
	}
	if n := len(callList(t, h, "/habtrack/tasks?q=thes")); n != 1 {
		t.Fatalf("search = %d, want 1", n)
	}
	if n := len(callList(t, h, "/habtrack/tasks?limit=1&offset=1")); n != 1 {
		t.Fatalf("paging = %d, want 1", n)
	}
	if code, _ := call(t, h, "GET", "/habtrack/tasks?type=bogus", ""); code != 400 {
		t.Fatalf("bad filter = %d, want 400", code)
	}

	code, sum := call(t, h, "GET", "/habtrack/summary", "")
	byType := sum["by_type"].(map[string]any)
	byStatus := sum["by_status"].(map[string]any)
	if code != 200 || sum["total"] != float64(3) || byType["daily"] != float64(1) ||
		byStatus["started"] != float64(1) || byStatus["done"] != float64(0) {
		t.Fatalf("summary = %d %v", code, sum)
	}

	// Deleting a category keeps its tasks.
	if code, _ := call(t, h, "DELETE", "/habtrack/categories/1", ""); code != 204 {
		t.Fatalf("delete category = %d", code)
	}
	if n := len(callList(t, h, "/habtrack/tasks?uncategorized=true")); n != 3 {
		t.Fatalf("tasks after category delete: uncategorized = %d, want 3", n)
	}

	if code, opts := call(t, h, "GET", "/habtrack/options", ""); code != 200 || len(opts["statuses"].([]any)) != 5 {
		t.Fatalf("options = %d %v", code, opts)
	}
}

func TestTaskPagesRespectTypeAndOffset(t *testing.T) {
	h := newTestServer(t)
	for _, typ := range []string{"daily", "weekly", "daily", "daily"} {
		code, _ := call(t, h, "POST", "/habtrack/tasks", `{"title":"Task","type":"`+typ+`"}`)
		if code != 201 {
			t.Fatalf("create returned %d", code)
		}
	}
	const path = "/habtrack/tasks?type=daily&limit=2&offset="
	first := callList(t, h, path+"0")
	last := callList(t, h, path+"2")
	if len(first) != 2 || len(last) != 1 || len(callList(t, h, path+"4")) != 0 {
		t.Fatal("unexpected filtered page sizes")
	}
	seen := map[any]bool{}
	for _, task := range append(first, last...) {
		if task["type"] != "daily" || seen[task["id"]] {
			t.Fatalf("unexpected task on page: %v", task)
		}
		seen[task["id"]] = true
	}
}

func TestDailyRepeatAcrossDST(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	_, err := store.db.Exec("INSERT INTO habtrack_tasks(title,type,deadline,repeat_timezone) VALUES ('Morning walk','daily','2026-03-07 14:00Z','America/New_York')")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 2; i++ {
		if err := store.advanceRepeats(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	var total, active, onTime int
	err = store.db.QueryRow("SELECT count(*), count(*) FILTER (WHERE repeat_timezone <> ''), count(*) FILTER (WHERE deadline = '2026-03-09 13:00Z') FROM habtrack_tasks").Scan(&total, &active, &onTime)
	if err != nil || total != 3 || active != 1 || onTime != 1 {
		t.Fatalf("total=%d active=%d onTime=%d error=%v", total, active, onTime, err)
	}
}
