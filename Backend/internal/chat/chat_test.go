package chat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/habtrack"
)

var clock = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

// fakeStore is an in-memory habtrack.Store. Methods it does not define panic,
// which would show up immediately if the agent used something unexpected.
type fakeStore struct {
	habtrack.Store
	cats  []habtrack.Category
	tasks []habtrack.Task
}

func (f *fakeStore) ListCategories(context.Context) ([]habtrack.Category, error) { return f.cats, nil }
func (f *fakeStore) CreateCategory(_ context.Context, name string, color *string) (habtrack.Category, error) {
	c := habtrack.Category{ID: int64(len(f.cats) + 1), Name: name, Color: color}
	f.cats = append(f.cats, c)
	return c, nil
}
func (f *fakeStore) CreateTask(_ context.Context, in habtrack.CreateTaskInput) (habtrack.Task, error) {
	t := habtrack.Task{
		ID: int64(len(f.tasks) + 1), Title: in.Title, Description: in.Description, Type: in.Type,
		Status: in.Status, CategoryID: in.CategoryID, Deadline: in.Deadline, RepeatZone: in.RepeatZone, CreatedAt: clock,
	}
	for _, c := range f.cats {
		if in.CategoryID != nil && c.ID == *in.CategoryID {
			name := c.Name
			t.CategoryName = &name
		}
	}
	f.tasks = append(f.tasks, t)
	return t, nil
}
func (f *fakeStore) ListTasks(_ context.Context, flt habtrack.TaskFilter) ([]habtrack.Task, int, error) {
	var out []habtrack.Task
	for _, t := range f.tasks {
		if flt.Type != nil && t.Type != *flt.Type {
			continue
		}
		out = append(out, t)
	}
	return out, len(out), nil
}
func (f *fakeStore) PatchTask(_ context.Context, id int64, in habtrack.UpdateTaskInput, c func() time.Time) (habtrack.Task, error) {
	for i, t := range f.tasks {
		if t.ID == id {
			updated, err := in.Apply(t, c())
			if err != nil {
				return habtrack.Task{}, err
			}
			f.tasks[i] = updated
			return updated, nil
		}
	}
	return habtrack.Task{}, habtrack.ErrNotFound
}

// fakeGemini plays back scripted answers and records every request it gets.
type fakeGemini struct {
	mu       sync.Mutex
	script   []string // JSON bodies to answer with, in order
	status   int      // HTTP status to use for all answers (200 when 0)
	requests []map[string]any
	keys     []string
}

func (g *fakeGemini) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	var req map[string]any
	_ = json.Unmarshal(body, &req)
	g.requests = append(g.requests, req)
	g.keys = append(g.keys, r.Header.Get("x-goog-api-key")+"|"+r.URL.Path)
	if g.status != 0 {
		w.WriteHeader(g.status)
		_, _ = w.Write([]byte(`{"error":{"code":1,"message":"quota","status":"RESOURCE_EXHAUSTED"}}`))
		return
	}
	if len(g.script) == 0 {
		w.WriteHeader(500)
		return
	}
	next := g.script[0]
	g.script = g.script[1:]
	_, _ = w.Write([]byte(next))
}

func callResponse(name, args, signature string) string {
	return `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"` + name +
		`","args":` + args + `},"thoughtSignature":"` + signature + `"}]}}]}`
}

func textResponse(s string) string {
	b, _ := json.Marshal(s)
	return `{"candidates":[{"content":{"role":"model","parts":[{"text":` + string(b) + `}]},"finishReason":"STOP"}]}`
}

func newAgent(t *testing.T, g *fakeGemini, store habtrack.Store) *Agent {
	t.Helper()
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	return &Agent{
		Client: &Client{APIKey: "secret-key", Model: "test-model", BaseURL: srv.URL},
		Store:  store,
		Now:    func() time.Time { return clock },
	}
}

func userSays(text string) []Message { return []Message{{Role: "user", Text: text}} }

func TestCreateTaskThroughTheModel(t *testing.T) {
	store := &fakeStore{cats: []habtrack.Category{{ID: 7, Name: "Study"}}}
	g := &fakeGemini{script: []string{
		callResponse("create_task",
			`{"title":"Read 20 pages","type":"daily","category":"study","deadline":"2026-12-06T18:00:00+05:30","repeat":true}`, "SIG-1"),
		textResponse("Added “Read 20 pages”."),
	}}
	res, err := newAgent(t, g, store).Reply(context.Background(), userSays("add reading daily"), "Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reply != "Added “Read 20 pages”." {
		t.Fatalf("reply = %q", res.Reply)
	}

	// The task really exists, with the category found by name and the repeat zone set.
	if len(store.tasks) != 1 {
		t.Fatalf("tasks = %d, want 1", len(store.tasks))
	}
	task := store.tasks[0]
	if task.Title != "Read 20 pages" || task.Type != habtrack.TypeDaily || task.CategoryID == nil || *task.CategoryID != 7 {
		t.Fatalf("task = %+v", task)
	}
	if task.RepeatZone != "Asia/Kolkata" || task.Status != habtrack.StatusPending {
		t.Fatalf("repeat/status = %q/%q", task.RepeatZone, task.Status)
	}
	if want := time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC); !task.Deadline.Equal(want) {
		t.Fatalf("deadline = %v, want %v", task.Deadline, want)
	}
	if len(res.Actions) != 1 || res.Actions[0].Kind != "task_created" || res.Actions[0].Task.ID != 1 {
		t.Fatalf("actions = %+v", res.Actions)
	}

	// Gemini 3 needs its thought signature sent back unchanged with the tool result.
	second, _ := json.Marshal(g.requests[1])
	for _, want := range []string{`"thoughtSignature":"SIG-1"`, `"functionResponse"`, `"created"`} {
		if !strings.Contains(string(second), want) {
			t.Fatalf("second request is missing %s:\n%s", want, second)
		}
	}
	// The key travels in a header, and the system prompt knows the time and categories.
	if g.keys[0] != "secret-key|/models/test-model:generateContent" {
		t.Fatalf("key/path = %q", g.keys[0])
	}
	first, _ := json.Marshal(g.requests[0])
	for _, want := range []string{"Asia/Kolkata", "+05:30", "Study", "create_task"} {
		if !strings.Contains(string(first), want) {
			t.Fatalf("first request is missing %q", want)
		}
	}
}

func TestToolErrorsGoBackToTheModel(t *testing.T) {
	store := &fakeStore{}
	g := &fakeGemini{script: []string{
		callResponse("create_task", `{"title":"Thesis","type":"long_term"}`, "A"),
		callResponse("create_task", `{"title":"Thesis","type":"long_term","deadline":"2027-03-01"}`, "B"),
		textResponse("Created."),
	}}
	res, err := newAgent(t, g, store).Reply(context.Background(), userSays("add thesis"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := json.Marshal(g.requests[1])
	if !strings.Contains(string(second), "deadline is required for long_term tasks") {
		t.Fatalf("the model was not told why the first call failed:\n%s", second)
	}
	if len(store.tasks) != 1 || len(res.Actions) != 1 {
		t.Fatalf("tasks=%d actions=%d, want 1 and 1", len(store.tasks), len(res.Actions))
	}
	// A bare date means 18:00 that day, as the system prompt says.
	if got := store.tasks[0].Deadline; got.Hour() != 18 || got.Minute() != 0 {
		t.Fatalf("deadline = %v, want 18:00", got)
	}
}

func TestUnknownCategoryIsNotInvented(t *testing.T) {
	store := &fakeStore{cats: []habtrack.Category{{ID: 1, Name: "Work"}}}
	g := &fakeGemini{script: []string{
		callResponse("create_task", `{"title":"Run","type":"daily","category":"Fitness"}`, "A"),
		textResponse("Shall I create a Fitness category?"),
	}}
	res, err := newAgent(t, g, store).Reply(context.Background(), userSays("run daily in fitness"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.tasks) != 0 || len(store.cats) != 1 || len(res.Actions) != 0 {
		t.Fatalf("nothing should change: tasks=%d cats=%d actions=%d", len(store.tasks), len(store.cats), len(res.Actions))
	}
	second, _ := json.Marshal(g.requests[1])
	if !strings.Contains(string(second), "Existing categories: [Work]") {
		t.Fatalf("model not given the real category names:\n%s", second)
	}
}

func TestUpdateTaskMarksDone(t *testing.T) {
	store := &fakeStore{tasks: []habtrack.Task{{ID: 4, Title: "Run", Type: habtrack.TypeDaily, Status: habtrack.StatusPending}}}
	g := &fakeGemini{script: []string{
		callResponse("update_task", `{"task_id":4,"status":"done"}`, "A"),
		textResponse("Marked done."),
	}}
	res, err := newAgent(t, g, store).Reply(context.Background(), userSays("finished running"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if store.tasks[0].Status != habtrack.StatusDone || store.tasks[0].CompletedAt == nil {
		t.Fatalf("task = %+v", store.tasks[0])
	}
	if res.Actions[0].Kind != "task_updated" {
		t.Fatalf("actions = %+v", res.Actions)
	}
}

func TestCreateCategoryAndUnknownTool(t *testing.T) {
	store := &fakeStore{}
	g := &fakeGemini{script: []string{
		callResponse("create_category", `{"name":"Fitness","color":"#dc1639"}`, "A"),
		callResponse("delete_task", `{"task_id":1}`, "B"),
		textResponse("Done; I can't delete."),
	}}
	res, err := newAgent(t, g, store).Reply(context.Background(), userSays("x"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.cats) != 1 || res.Actions[0].Kind != "category_created" {
		t.Fatalf("cats=%v actions=%+v", store.cats, res.Actions)
	}
	third, _ := json.Marshal(g.requests[2])
	if !strings.Contains(string(third), "unknown tool delete_task") {
		t.Fatalf("a made-up tool must be refused:\n%s", third)
	}
}

func TestReplyIncludesRequestedTaskWidget(t *testing.T) {
	g := &fakeGemini{script: []string{
		callResponse("list_tasks", `{"type":"daily"}`, "S"),
		textResponse("Here are your **daily tasks**."),
	}}
	store := &fakeStore{tasks: []habtrack.Task{
		{ID: 4, Title: "Read", Type: "daily", Status: "pending"},
		{ID: 5, Title: "Plan", Type: "weekly", Status: "pending"},
	}}
	res, err := newAgent(t, g, store).Reply(context.Background(), userSays("List daily tasks"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reply != "Here are your **daily tasks**." || len(res.Actions) != 0 {
		t.Fatalf("unexpected reply: %+v", res)
	}
	if len(res.Widgets) != 1 {
		t.Fatalf("widgets = %+v", res.Widgets)
	}
	w := &res.Widgets[0]
	if w.Kind != "task_list" || w.Total != 1 || len(w.Tasks) != 1 || w.Tasks[0]["id"] != int64(4) {
		t.Fatalf("unexpected task widget: %+v", w)
	}
}

func TestDraftAlongsideSummary(t *testing.T) {
	g := &fakeGemini{script: []string{
		callResponse("list_tasks", `{"lookup_only":true}`, "1"),
		callResponse("get_summary", `{}`, "2"),
		callResponse("draft_task", `{"title":"Read","type":"daily"}`, "3"),
		textResponse("Review the draft."),
	}}
	store := &fakeStore{Store: summaryStore{}}
	res, err := newAgent(t, g, store).Reply(context.Background(), userSays("Summarize my tasks and plan a reading task"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Widgets) != 2 || res.Widgets[0].Kind != "task_summary" || res.Widgets[1].Draft.Title != "Read" {
		t.Fatalf("unexpected widgets: %+v", res.Widgets)
	}
	if len(store.tasks) != 0 || len(res.Actions) != 0 {
		t.Fatal("a draft must wait for the user to save")
	}
}

func TestStopsAfterMaxSteps(t *testing.T) {
	g := &fakeGemini{}
	for i := 0; i < maxSteps+2; i++ {
		g.script = append(g.script, callResponse("get_summary", `{}`, "S"))
	}
	store := &fakeStore{}
	store.Store = summaryStore{}
	res, err := newAgent(t, g, store).Reply(context.Background(), userSays("loop"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reply != unfinishedText || len(g.requests) != maxSteps {
		t.Fatalf("reply=%q requests=%d", res.Reply, len(g.requests))
	}
}

// summaryStore answers Summary only.
type summaryStore struct{ habtrack.Store }

func (summaryStore) Summary(context.Context, time.Time) (habtrack.Summary, error) {
	return habtrack.Summary{Total: 3}, nil
}

func TestBusyAndRejectedAnswers(t *testing.T) {
	g := &fakeGemini{status: 429}
	_, err := newAgent(t, g, &fakeStore{}).Reply(context.Background(), userSays("hi"), "UTC")
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	g = &fakeGemini{status: 403}
	_, err = newAgent(t, g, &fakeStore{}).Reply(context.Background(), userSays("hi"), "UTC")
	var api *APIError
	if !errors.As(err, &api) || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("err = %v (must be an APIError without the key)", err)
	}
}

func TestCleanHistory(t *testing.T) {
	long := strings.Repeat("a", maxMessageLen+1)
	tests := []struct {
		name string
		in   []Message
		ok   bool
		want int
	}{
		{"empty", nil, false, 0},
		{"bad role", []Message{{Role: "system", Text: "x"}}, false, 0},
		{"too long", []Message{{Role: "user", Text: long}}, false, 0},
		{"ends with assistant", []Message{{Role: "user", Text: "a"}, {Role: "assistant", Text: "b"}}, false, 0},
		{"leading assistant dropped", []Message{{Role: "assistant", Text: "hi"}, {Role: "user", Text: "a"}}, true, 1},
		{"blank skipped", []Message{{Role: "user", Text: "a"}, {Role: "assistant", Text: "  "}, {Role: "user", Text: "b"}}, true, 2},
	}
	for _, tc := range tests {
		got, err := cleanHistory(tc.in)
		if (err == nil) != tc.ok || (tc.ok && len(got) != tc.want) {
			t.Errorf("%s: got %d messages, err=%v", tc.name, len(got), err)
		}
	}
	many := make([]Message, 0, 60)
	for i := 0; i < 60; i++ {
		many = append(many, Message{Role: "user", Text: "m"})
	}
	if got, _ := cleanHistory(many); len(got) != maxHistory {
		t.Errorf("history kept %d messages, want %d", len(got), maxHistory)
	}
}

func TestParseWhen(t *testing.T) {
	tb := &toolbox{loc: time.FixedZone("IST", 5*3600+1800)}
	tests := map[string]time.Time{
		"2026-12-06T18:00:00+05:30": time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC),
		"2026-12-06T18:00":          time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC),
		"2026-12-06":                time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC), // bare date = 18:00 local
	}
	for in, want := range tests {
		got, err := tb.parseWhen(in)
		if err != nil || !got.Equal(want) {
			t.Errorf("parseWhen(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := tb.parseWhen("next tuesday"); err == nil {
		t.Error("free text must be rejected")
	}
}

func TestHandler(t *testing.T) {
	post := func(h *Handler, body string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		h.Register(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/chat/messages", strings.NewReader(body)))
		return rec
	}
	if rec := post(&Handler{}, `{"messages":[{"role":"user","text":"hi"}]}`); rec.Code != 503 {
		t.Errorf("no key: status = %d, want 503", rec.Code)
	}

	g := &fakeGemini{script: []string{textResponse("Hello!")}}
	h := &Handler{Agent: newAgent(t, g, &fakeStore{})}
	rec := post(h, `{"messages":[{"role":"user","text":"hi"}],"timezone":"UTC"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"reply":"Hello!"`) || !strings.Contains(rec.Body.String(), `"actions":[]`) {
		t.Errorf("status=%d body=%s", rec.Code, rec.Body)
	}
	if rec := post(h, `{"messages":[{"role":"assistant","text":"hi"}]}`); rec.Code != 400 {
		t.Errorf("bad history: status = %d, want 400", rec.Code)
	}
	if rec := post(h, `not json`); rec.Code != 400 {
		t.Errorf("bad json: status = %d, want 400", rec.Code)
	}

	busy := &Handler{Agent: newAgent(t, &fakeGemini{status: 429}, &fakeStore{})}
	if rec := post(busy, `{"messages":[{"role":"user","text":"hi"}]}`); rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Errorf("busy: status = %d", rec.Code)
	}
	bad := &Handler{Agent: newAgent(t, &fakeGemini{status: 403}, &fakeStore{})}
	rec = post(bad, `{"messages":[{"role":"user","text":"hi"}]}`)
	if rec.Code != 502 || strings.Contains(rec.Body.String(), "secret-key") {
		t.Errorf("rejected: status = %d body = %s", rec.Code, rec.Body)
	}

	status := httptest.NewRecorder()
	mux := http.NewServeMux()
	(&Handler{Model: "m"}).Register(mux)
	mux.ServeHTTP(status, httptest.NewRequest("GET", "/chat/status", nil))
	if !strings.Contains(status.Body.String(), `"enabled":false`) {
		t.Errorf("status body = %s", status.Body)
	}
}
