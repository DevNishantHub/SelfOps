package habtrack

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/DevNishantHub/SelfOps/Backend/internal/users/userstest"
)

func TestUsersNeverSeeEachOthersTasks(t *testing.T) {
	store := newTestStore(t)
	mux := http.NewServeMux()
	NewHandler(store).Register(mux)
	a := userstest.As(mux, userstest.Create(t, store.db, "a@test.dev"))
	b := userstest.As(mux, userstest.Create(t, store.db, "b@test.dev"))

	_, cat := call(t, a, "POST", "/habtrack/categories", `{"name":"Study"}`)
	catID := int64(cat["id"].(float64))
	_, task := call(t, a, "POST", "/habtrack/tasks", `{"title":"Thesis","type":"daily","category_id":`+itoa(catID)+`}`)
	taskID := itoa(int64(task["id"].(float64)))

	if got := callList(t, b, "/habtrack/tasks"); len(got) != 0 {
		t.Fatalf("B sees A's tasks: %v", got)
	}
	if got := callList(t, b, "/habtrack/categories"); len(got) != 0 {
		t.Fatalf("B sees A's categories: %v", got)
	}
	if _, sum := call(t, b, "GET", "/habtrack/summary", ""); sum["total"] != float64(0) {
		t.Fatalf("B's summary counts A's tasks: %v", sum)
	}
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/habtrack/tasks/" + taskID, ""},
		{"PATCH", "/habtrack/tasks/" + taskID, `{"title":"Hacked"}`},
		{"PATCH", "/habtrack/tasks/" + taskID + "/status", `{"status":"done"}`},
		{"DELETE", "/habtrack/tasks/" + taskID, ""},
		{"GET", "/habtrack/categories/" + itoa(catID), ""},
		{"PATCH", "/habtrack/categories/" + itoa(catID), `{"name":"Hacked"}`},
		{"DELETE", "/habtrack/categories/" + itoa(catID), ""},
	} {
		if code, _ := call(t, b, c.method, c.path, c.body); code != 404 {
			t.Errorf("B %s %s = %d, want 404", c.method, c.path, code)
		}
	}
	// B cannot file a task under A's category.
	if code, _ := call(t, b, "POST", "/habtrack/tasks", `{"title":"x","type":"daily","category_id":`+itoa(catID)+`}`); code != 400 {
		t.Errorf("task in A's category = %d, want 400", code)
	}
	// Same category name is fine for each person.
	if code, _ := call(t, b, "POST", "/habtrack/categories", `{"name":"Study"}`); code != 201 {
		t.Errorf("B's own 'Study' = %d, want 201", code)
	}
	// A is untouched.
	if _, got := call(t, a, "GET", "/habtrack/tasks/"+taskID, ""); got["title"] != "Thesis" {
		t.Errorf("A's task changed: %v", got)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
