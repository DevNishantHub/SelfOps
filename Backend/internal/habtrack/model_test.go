package habtrack

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func TestCreateValidation(t *testing.T) {
	future := testNow.Add(24 * time.Hour)
	past := testNow.Add(-time.Hour)

	tests := []struct {
		name    string
		in      CreateTaskInput
		wantErr string // empty = must be valid
	}{
		{"minimal daily", CreateTaskInput{Title: "Run", Type: TypeDaily}, ""},
		{"long term with deadline", CreateTaskInput{Title: "Book", Type: TypeLongTerm, Deadline: &future}, ""},
		{"missing title", CreateTaskInput{Title: "   ", Type: TypeDaily}, "title is required"},
		{"long title", CreateTaskInput{Title: strings.Repeat("a", 201), Type: TypeDaily}, "at most 200"},
		{"bad type", CreateTaskInput{Title: "x", Type: "monthly"}, "type must be"},
		{"missing type", CreateTaskInput{Title: "x"}, "type must be"},
		{"bad status", CreateTaskInput{Title: "x", Type: TypeDaily, Status: "nope"}, "status must be"},
		{"long term needs deadline", CreateTaskInput{Title: "x", Type: TypeLongTerm}, "deadline is required"},
		{"past deadline", CreateTaskInput{Title: "x", Type: TypeDaily, Deadline: &past}, "in the past"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.in.Validate(testNow)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestCreateDefaultsStatusToPending(t *testing.T) {
	in := CreateTaskInput{Title: " Run ", Type: TypeDaily}
	if err := in.Validate(testNow); err != nil {
		t.Fatal(err)
	}
	if in.Status != StatusPending || in.Title != "Run" {
		t.Fatalf("got status=%q title=%q", in.Status, in.Title)
	}
}

func TestUpdateDistinguishesMissingFromNull(t *testing.T) {
	deadline := testNow.Add(time.Hour)
	base := Task{ID: 1, Title: "a", Type: TypeDaily, Status: StatusPending,
		CategoryID: ptr(int64(7)), Deadline: &deadline}

	var untouched UpdateTaskInput
	if err := json.Unmarshal([]byte(`{"title":"b"}`), &untouched); err != nil {
		t.Fatal(err)
	}
	got, err := untouched.Apply(base, testNow)
	if err != nil || got.CategoryID == nil || got.Deadline == nil || got.Title != "b" {
		t.Fatalf("missing fields must stay: %+v err=%v", got, err)
	}

	var cleared UpdateTaskInput
	if err := json.Unmarshal([]byte(`{"category_id":null,"deadline":null}`), &cleared); err != nil {
		t.Fatal(err)
	}
	got, err = cleared.Apply(base, testNow)
	if err != nil || got.CategoryID != nil || got.Deadline != nil {
		t.Fatalf("null must clear: %+v err=%v", got, err)
	}
}

func TestUpdateKeepsLongTermDeadlineRule(t *testing.T) {
	deadline := testNow.Add(time.Hour)
	base := Task{Title: "a", Type: TypeLongTerm, Status: StatusPending, Deadline: &deadline}

	var in UpdateTaskInput
	_ = json.Unmarshal([]byte(`{"deadline":null}`), &in)
	if _, err := in.Apply(base, testNow); err == nil {
		t.Fatal("clearing the deadline of a long_term task must fail")
	}
}

func patch(t *testing.T, body string) UpdateTaskInput {
	t.Helper()
	var in UpdateTaskInput
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestUpdateRejectsNullForRequiredFields(t *testing.T) {
	base := Task{Title: "a", Type: TypeDaily, Status: StatusPending}
	for _, field := range []string{"title", "type", "status"} {
		_, err := patch(t, `{"`+field+`":null}`).Apply(base, testNow)
		if err == nil || !strings.Contains(err.Error(), field+" cannot be null") {
			t.Errorf("%s: error = %v, want a null rejection", field, err)
		}
	}
	got, err := patch(t, `{"description":null}`).Apply(Task{Title: "a", Type: TypeDaily, Description: "old"}, testNow)
	if err != nil || got.Description != "" {
		t.Fatalf("null description must clear it: %+v err=%v", got, err)
	}
}

func TestUpdateDeadlineInThePast(t *testing.T) {
	past := testNow.Add(-time.Hour)
	base := Task{Title: "a", Type: TypeDaily, Status: StatusPending, Deadline: &past}

	// Re-sending the unchanged (already past) deadline is allowed: editing an overdue task.
	if _, err := patch(t, `{"deadline":"`+past.Format(time.RFC3339)+`"}`).Apply(base, testNow); err != nil {
		t.Fatalf("unchanged past deadline: %v", err)
	}
	// Moving it to a different past time is not.
	earlier := past.Add(-time.Hour).Format(time.RFC3339)
	if _, err := patch(t, `{"deadline":"`+earlier+`"}`).Apply(base, testNow); err == nil {
		t.Fatal("a new past deadline must be rejected")
	}
}

func TestUpdateRepeatRules(t *testing.T) {
	deadline := testNow.Add(time.Hour)
	repeating := Task{Title: "a", Type: TypeDaily, Status: StatusPending, Deadline: &deadline, RepeatZone: "Asia/Kolkata"}

	if _, err := patch(t, `{"deadline":null}`).Apply(repeating, testNow); err == nil {
		t.Fatal("clearing the deadline of a repeating task must fail")
	}
	got, err := patch(t, `{"type":"long_term"}`).Apply(repeating, testNow)
	if err != nil || got.RepeatZone != "" {
		t.Fatalf("switching to long_term must stop repeating: %+v err=%v", got, err)
	}
	if _, err := patch(t, `{"type":"long_term","repeat_timezone":"UTC"}`).Apply(repeating, testNow); err == nil {
		t.Fatal("long_term plus an explicit repeat zone must fail")
	}
	if _, err := patch(t, `{"repeat_timezone":"Mars/Base"}`).Apply(repeating, testNow); err == nil {
		t.Fatal("unknown timezone must fail")
	}
	old := testNow.Add(-24 * time.Hour)
	history := Task{Title: "a", Type: TypeDaily, Status: StatusDone, Deadline: &deadline, SupersededAt: &old}
	if _, err := patch(t, `{"repeat_timezone":"UTC"}`).Apply(history, testNow); err == nil {
		t.Fatal("a superseded occurrence must not be made repeating")
	}
}

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`50%_\x`); got != `50\%\_\\x` {
		t.Fatalf("escapeLike = %q", got)
	}
}

func TestStatusTracksCompletedAt(t *testing.T) {
	task := Task{Status: StatusStarted}

	task.setStatus(StatusDone, testNow)
	if task.CompletedAt == nil || !task.CompletedAt.Equal(testNow) {
		t.Fatal("done must stamp completed_at")
	}

	later := testNow.Add(time.Hour)
	task.setStatus(StatusDone, later) // same status again: no change
	if !task.CompletedAt.Equal(testNow) {
		t.Fatal("repeating done must not move completed_at")
	}

	task.setStatus(StatusStalled, later)
	if task.CompletedAt != nil {
		t.Fatal("leaving done must clear completed_at")
	}
}

func TestMarkOverdue(t *testing.T) {
	past, future := testNow.Add(-time.Hour), testNow.Add(time.Hour)
	tests := []struct {
		name string
		task Task
		want bool
	}{
		{"past and pending", Task{Deadline: &past, Status: StatusPending}, true},
		{"past but done", Task{Deadline: &past, Status: StatusDone}, false},
		{"future", Task{Deadline: &future, Status: StatusPending}, false},
		{"no deadline", Task{Status: StatusPending}, false},
	}
	for _, tc := range tests {
		tc.task.MarkOverdue(testNow)
		if tc.task.IsOverdue != tc.want {
			t.Errorf("%s: IsOverdue = %v, want %v", tc.name, tc.task.IsOverdue, tc.want)
		}
	}
}
