package habtrack

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"crypto/rand"
	"encoding/hex"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users/userstest"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

// newTestServer starts the full HabTrack API against a real PostgreSQL.
// Set TEST_DATABASE_URL to run these tests; they are skipped otherwise.
// Each test owns a fresh schema.
func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	store := newTestStore(t)
	mux := http.NewServeMux()
	NewHandler(store).Register(mux)
	return userstest.As(mux, userstest.Create(t, store.db, "owner@test.dev"))
}

func newTestStore(t *testing.T) *PostgresStore {
	t.Helper()
	db := newTestDB(t)
	if err := database.Migrate(context.Background(), db, migrations.Files); err != nil {
		t.Fatal(err)
	}
	return NewPostgresStore(db)
}

// newTestDB returns a connection to a fresh, empty schema (no tables yet).
func newTestDB(t *testing.T) *sql.DB {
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
	return db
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

func countTasks(t *testing.T, store *PostgresStore, where string) int {
	t.Helper()
	var n int
	if err := store.db.QueryRow("SELECT count(*) FROM habtrack_tasks WHERE " + where).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDailyRepeatAcrossDST(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	_, err := store.db.Exec("INSERT INTO habtrack_tasks(title,type,deadline,repeat_timezone) VALUES ('Morning walk','daily','2026-03-07 14:00Z','America/New_York')")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 2; i++ { // the second run must change nothing
		if err := store.AdvanceRepeats(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	// Missed days are skipped: the old row becomes history and one new row
	// covers today, still at 09:00 local time across the DST change.
	if n := countTasks(t, store, "true"); n != 2 {
		t.Fatalf("rows = %d, want 2 (history + today)", n)
	}
	if n := countTasks(t, store, "repeat_timezone <> '' AND superseded_at IS NULL AND deadline = '2026-03-09 13:00Z'"); n != 1 {
		t.Fatalf("active occurrence at the right local time = %d, want 1", n)
	}
	if n := countTasks(t, store, "superseded_at IS NOT NULL AND repeat_timezone = '' AND series_id = (SELECT series_id FROM habtrack_tasks WHERE repeat_timezone <> '')"); n != 1 {
		t.Fatalf("history row in the same series = %d, want 1", n)
	}
}

func TestDailyRepeatWithCalcuttaAlias(t *testing.T) {
	store := newTestStore(t)
	_, err := store.db.Exec(`
		INSERT INTO habtrack_tasks (title, type, deadline, repeat_timezone)
		VALUES ('Morning walk', 'daily', '2026-12-05 03:30Z', 'Asia/Calcutta')`)
	if err != nil {
		t.Fatal(err)
	}

	// It is already December 6 in Kolkata, but still December 5 in UTC.
	now := time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	if err := store.AdvanceRepeats(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if n := countTasks(t, store, "repeat_timezone = 'Asia/Calcutta' AND superseded_at IS NULL AND deadline = '2026-12-06 03:30Z'"); n != 1 {
		t.Fatalf("active occurrence at 09:00 local time = %d, want 1", n)
	}
}

func TestLongAbsenceCreatesOneOccurrence(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.db.Exec("INSERT INTO habtrack_tasks(title,type,deadline,repeat_timezone) VALUES ('Read','daily','2026-01-01 15:00Z','UTC')"); err != nil {
		t.Fatal(err)
	}
	if err := store.AdvanceRepeats(ctx, time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if n := countTasks(t, store, "superseded_at IS NULL"); n != 1 {
		t.Fatalf("active rows after 11 months away = %d, want 1", n)
	}
	if n := countTasks(t, store, "true"); n != 2 {
		t.Fatalf("total rows = %d, want 2 (no backfill)", n)
	}
}

func TestWeeklyRepeatKeepsWeekday(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	// Monday 2026-11-02 18:00 UTC; "now" is 17 days later, so the current week's
	// occurrence is Monday 2026-11-16 (14 days on), not the 19th.
	if _, err := store.db.Exec("INSERT INTO habtrack_tasks(title,type,deadline,repeat_timezone) VALUES ('Review','weekly','2026-11-02 18:00Z','UTC')"); err != nil {
		t.Fatal(err)
	}
	if err := store.AdvanceRepeats(ctx, time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if n := countTasks(t, store, "superseded_at IS NULL AND deadline = '2026-11-16 18:00Z'"); n != 1 {
		t.Fatal("weekly occurrence did not land on the same weekday")
	}
}

func TestHistoryIsHiddenButReachable(t *testing.T) {
	store := newTestStore(t)
	h := NewHandler(store)
	inner := http.NewServeMux()
	h.Register(inner)
	uid := userstest.Create(t, store.db, "owner@test.dev")
	mux := userstest.As(inner, uid)
	ctx := context.Background()
	if _, err := store.db.Exec("INSERT INTO habtrack_tasks(title,type,deadline,repeat_timezone,user_id) VALUES ('Stretch','daily','2026-11-01 10:00Z','UTC',$1)", uid); err != nil {
		t.Fatal(err)
	}
	if err := store.AdvanceRepeats(ctx, time.Date(2026, 11, 3, 8, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}

	if n := len(callList(t, mux, "/habtrack/tasks")); n != 1 {
		t.Fatalf("default list = %d, want only the current occurrence", n)
	}
	if n := len(callList(t, mux, "/habtrack/tasks?include_history=true")); n != 2 {
		t.Fatalf("with history = %d, want 2", n)
	}
	if got := callList(t, mux, "/habtrack/tasks?include_history=true&newest_first=true"); len(got) != 2 || got[0]["superseded_at"] != nil {
		t.Fatalf("newest_first must list the current occurrence first: %v", got)
	}
	current := callList(t, mux, "/habtrack/tasks")[0]
	series := int64(current["series_id"].(float64))
	if n := len(callList(t, mux, "/habtrack/tasks?series_id="+strconv.FormatInt(series, 10))); n != 2 {
		t.Fatalf("by series = %d, want 2", n)
	}
	_, sum := call(t, mux, "GET", "/habtrack/summary", "")
	if sum["total"] != float64(1) {
		t.Fatalf("summary total = %v, want 1 (history excluded)", sum["total"])
	}
}

func TestListTotalCountAndSearchEscaping(t *testing.T) {
	h := newTestServer(t)
	for _, title := range []string{"Save 50% of pay", "Save 500 pages", "a_b", "axb"} {
		if code, _ := call(t, h, "POST", "/habtrack/tasks", `{"title":"`+title+`","type":"daily"}`); code != 201 {
			t.Fatalf("create %q = %d", title, code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/habtrack/tasks?limit=1&q=50%25", nil))
	if rec.Code != 200 || rec.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("q=50%% -> %d, total %q (the %% must match literally)", rec.Code, rec.Header().Get("X-Total-Count"))
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/habtrack/tasks?limit=1&q=a_b", nil))
	if rec.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("q=a_b total = %q, want 1 (_ must match literally)", rec.Header().Get("X-Total-Count"))
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/habtrack/tasks?limit=2", nil))
	if rec.Header().Get("X-Total-Count") != "4" {
		t.Fatalf("total = %q, want 4 regardless of limit", rec.Header().Get("X-Total-Count"))
	}
}

func TestOpenFirstOrdering(t *testing.T) {
	h := newTestServer(t)
	call(t, h, "POST", "/habtrack/tasks", `{"title":"finished","type":"daily","status":"done"}`)
	call(t, h, "POST", "/habtrack/tasks", `{"title":"open","type":"daily"}`)
	got := callList(t, h, "/habtrack/tasks?open_first=true")
	if len(got) != 2 || got[0]["title"] != "open" {
		t.Fatalf("open_first order = %v", got)
	}
}

func TestDatabaseRejectsInconsistentCompletion(t *testing.T) {
	store := newTestStore(t)
	if _, err := store.db.Exec("INSERT INTO habtrack_tasks(title,type,status) VALUES ('x','daily','done')"); err == nil {
		t.Fatal("a done task without completed_at must violate the CHECK constraint")
	}
}

// TestMigration0003CleansUpLegacyRepeats upgrades a database that holds rows
// made by the old repeat implementation (one visible row per past day).
func TestMigration0003CleansUpLegacyRepeats(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	old := fstest.MapFS{}
	for _, name := range []string{"0001_habtrack.sql", "0002_task_repetition.sql"} {
		body, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	if err := database.Migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	_, err := db.Exec(`
		INSERT INTO habtrack_tasks(title,type,deadline,repeat_timezone,status,completed_at) VALUES
		 ('Walk','daily','2026-12-01 10:00Z','',  'done', now()),
		 ('Walk','daily','2026-12-02 10:00Z','',  'pending', NULL),
		 ('Walk','daily','2026-12-03 10:00Z','UTC','pending', NULL),
		 ('One-off','daily','2026-12-01 10:00Z','','pending', NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	// Corrupt-looking rows the new CHECK constraint must be able to cope with.
	if _, err := db.Exec(`INSERT INTO habtrack_tasks(title,type,status) VALUES ('Odd','daily','done')`); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, db, migrations.Files); err != nil {
		t.Fatalf("upgrade failed: %v", err)
	}
	store := NewPostgresStore(db)
	count := func(where string) int { return countTasks(t, store, where) }
	if n := count("superseded_at IS NOT NULL AND title = 'Walk'"); n != 2 {
		t.Fatalf("legacy history rows hidden = %d, want 2", n)
	}
	if n := count("superseded_at IS NULL AND title = 'Walk' AND repeat_timezone = 'UTC'"); n != 1 {
		t.Fatal("the active repeating row must stay visible")
	}
	if n := count("title = 'One-off' AND superseded_at IS NULL"); n != 1 {
		t.Fatal("an unrelated task must not be hidden")
	}
	if n := count("title = 'Odd' AND completed_at IS NOT NULL"); n != 1 {
		t.Fatal("a done task without completed_at must be repaired")
	}
	if n := count("title = 'Walk' AND series_id = (SELECT id FROM habtrack_tasks WHERE repeat_timezone = 'UTC')"); n != 3 {
		t.Fatalf("rows linked into one series = %d, want 3", n)
	}
}
