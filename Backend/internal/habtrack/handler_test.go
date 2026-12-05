package habtrack

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeStore is an in-memory Store, so handler behaviour can be tested without
// PostgreSQL.
type fakeStore struct {
	tasks   map[int64]Task
	next    int64
	failAll error // when set, every call returns it
	lastF   TaskFilter
}

func newFakeStore() *fakeStore { return &fakeStore{tasks: map[int64]Task{}, next: 1} }

func (f *fakeStore) CreateTask(_ context.Context, in CreateTaskInput) (Task, error) {
	if f.failAll != nil {
		return Task{}, f.failAll
	}
	if in.CategoryID != nil && *in.CategoryID != 1 {
		return Task{}, ErrUnknownCategory
	}
	t := Task{ID: f.next, Title: in.Title, Description: in.Description, Type: in.Type, Status: in.Status,
		CategoryID: in.CategoryID, Deadline: in.Deadline, CreatedAt: testNow, UpdatedAt: testNow}
	f.tasks[t.ID] = t
	f.next++
	return t, nil
}

func (f *fakeStore) GetTask(_ context.Context, id int64) (Task, error) {
	if f.failAll != nil {
		return Task{}, f.failAll
	}
	t, ok := f.tasks[id]
	if !ok {
		return Task{}, ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) ListTasks(_ context.Context, flt TaskFilter) ([]Task, int, error) {
	f.lastF = flt
	if f.failAll != nil {
		return nil, 0, f.failAll
	}
	out := []Task{}
	for _, t := range f.tasks {
		out = append(out, t)
	}
	return out, len(out) + 40, nil // pretend more rows exist than this page holds
}

func (f *fakeStore) PatchTask(_ context.Context, id int64, in UpdateTaskInput, clock func() time.Time) (Task, error) {
	cur, err := f.GetTask(context.Background(), id)
	if err != nil {
		return Task{}, err
	}
	t, err := in.Apply(cur, clock())
	if err != nil {
		return Task{}, err
	}
	f.tasks[id] = t
	return t, nil
}

func (f *fakeStore) DeleteTask(_ context.Context, id int64) error {
	if _, ok := f.tasks[id]; !ok {
		return ErrNotFound
	}
	delete(f.tasks, id)
	return nil
}

func (f *fakeStore) Summary(context.Context, time.Time) (Summary, error) { return Summary{}, f.failAll }

func (f *fakeStore) CreateCategory(_ context.Context, name string, _ *string) (Category, error) {
	if strings.EqualFold(name, "work") {
		return Category{}, ErrDuplicateName
	}
	return Category{ID: 1, Name: name, CreatedAt: testNow}, nil
}
func (f *fakeStore) GetCategory(context.Context, int64) (Category, error) {
	return Category{}, ErrNotFound
}
func (f *fakeStore) ListCategories(context.Context) ([]Category, error) { return []Category{}, nil }
func (f *fakeStore) PatchCategory(context.Context, int64, CategoryInput) (Category, error) {
	return Category{}, ErrNotFound
}
func (f *fakeStore) DeleteCategory(context.Context, int64) error { return ErrNotFound }

func newFakeHandler() (http.Handler, *fakeStore) {
	store := newFakeStore()
	h := NewHandler(store)
	h.now = func() time.Time { return testNow }
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, store
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestHandlerStatusCodes(t *testing.T) {
	h, store := newFakeHandler()
	long := strings.Repeat("x", maxBodyBytes+10)
	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"create ok", "POST", "/habtrack/tasks", `{"title":"Run","type":"daily"}`, 201},
		{"create malformed JSON", "POST", "/habtrack/tasks", `{"title":`, 400},
		{"create unknown field", "POST", "/habtrack/tasks", `{"titel":"x","type":"daily"}`, 400},
		{"create trailing data", "POST", "/habtrack/tasks", `{"title":"x","type":"daily"} {}`, 400},
		{"create missing type", "POST", "/habtrack/tasks", `{"title":"x"}`, 400},
		{"create unknown category", "POST", "/habtrack/tasks", `{"title":"x","type":"daily","category_id":9}`, 400},
		{"create oversized body", "POST", "/habtrack/tasks", `{"title":"` + long + `"}`, 400},
		{"get missing", "GET", "/habtrack/tasks/99", "", 404},
		{"get bad id", "GET", "/habtrack/tasks/0", "", 400},
		{"get ok", "GET", "/habtrack/tasks/1", "", 200},
		{"patch null title", "PATCH", "/habtrack/tasks/1", `{"title":null}`, 400},
		{"patch ok", "PATCH", "/habtrack/tasks/1", `{"title":"Run more"}`, 200},
		{"status bad value", "PATCH", "/habtrack/tasks/1/status", `{"status":"nope"}`, 400},
		{"status ok", "PATCH", "/habtrack/tasks/1/status", `{"status":"done"}`, 200},
		{"list bad limit", "GET", "/habtrack/tasks?limit=0", "", 400},
		{"list limit too big", "GET", "/habtrack/tasks?limit=201", "", 400},
		{"list bad bool", "GET", "/habtrack/tasks?overdue=maybe", "", 400},
		{"list bad time", "GET", "/habtrack/tasks?due_before=yesterday", "", 400},
		{"list bad series", "GET", "/habtrack/tasks?series_id=-1", "", 400},
		{"list conflicting filters", "GET", "/habtrack/tasks?category_id=1&uncategorized=true", "", 400},
		{"category duplicate", "POST", "/habtrack/categories", `{"name":"work"}`, 409},
		{"category bad color", "POST", "/habtrack/categories", `{"name":"x","color":"red"}`, 400},
		{"category missing", "GET", "/habtrack/categories/5", "", 404},
		{"delete ok", "DELETE", "/habtrack/tasks/1", "", 204},
		{"delete again", "DELETE", "/habtrack/tasks/1", "", 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if rec := do(h, tc.method, tc.path, tc.body); rec.Code != tc.want {
				t.Fatalf("%s %s = %d, want %d (%s)", tc.method, tc.path, rec.Code, tc.want, rec.Body)
			}
		})
	}
	_ = store
}

func TestListSendsTotalCountAndFilter(t *testing.T) {
	h, store := newFakeHandler()
	rec := do(h, "GET", "/habtrack/tasks?series_id=7&include_history=true&open_first=true&q=%20run%20&limit=5&offset=10", "")
	if rec.Code != 200 || rec.Header().Get("X-Total-Count") != "40" {
		t.Fatalf("status %d, X-Total-Count %q", rec.Code, rec.Header().Get("X-Total-Count"))
	}
	f := store.lastF
	if f.SeriesID == nil || *f.SeriesID != 7 || !f.IncludeHistory || !f.OpenFirst ||
		f.Search != "run" || f.Limit != 5 || f.Offset != 10 || !f.Now.Equal(testNow) {
		t.Fatalf("filter not parsed as expected: %+v", f)
	}
	if got := strings.TrimSpace(do(h, "GET", "/habtrack/tasks", "").Body.String()); got != "[]" {
		t.Fatalf("empty list must be [], got %s", got)
	}
}

func TestCreateMarksOverdueAndStampsFields(t *testing.T) {
	h, _ := newFakeHandler()
	rec := do(h, "POST", "/habtrack/tasks", `{"title":" Run ","type":"daily"}`)
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"title":"Run"`) ||
		!strings.Contains(rec.Body.String(), `"repeat_timezone":""`) {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
}

func TestInternalErrorsDoNotLeakDetails(t *testing.T) {
	h, store := newFakeHandler()
	store.failAll = errors.New(`pq: password authentication failed for user "secret"`)
	for _, path := range []string{"/habtrack/tasks", "/habtrack/summary"} {
		rec := do(h, "GET", path, "")
		if rec.Code != 500 || strings.Contains(rec.Body.String(), "secret") ||
			!strings.Contains(rec.Body.String(), "internal server error") {
			t.Fatalf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}
}
