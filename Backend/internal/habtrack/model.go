// Package habtrack implements the HabTrack backend: tasks (daily, weekly or
// long term), task categories and task status tracking.
//
// File map:
//
//	model.go     data types, allowed values and input validation
//	store.go     Store interface (what the handlers need from a database)
//	postgres.go  Store implementation backed by PostgreSQL
//	handler.go   HTTP handlers and route registration
//	json.go      small JSON request/response helpers
package habtrack

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"
)

// TaskType says how often / how long a task lives.
type TaskType string

const (
	TypeDaily    TaskType = "daily"
	TypeWeekly   TaskType = "weekly"
	TypeLongTerm TaskType = "long_term"
)

// Status says how far along a task is.
type Status string

const (
	StatusPending       Status = "pending"
	StatusStarted       Status = "started"
	StatusStalled       Status = "stalled"
	StatusPartiallyDone Status = "partially_done"
	StatusDone          Status = "done"
)

// AllTypes and AllStatuses list every allowed value, in display order.
// They are also served by GET /habtrack/options for frontend dropdowns.
var (
	AllTypes    = []TaskType{TypeDaily, TypeWeekly, TypeLongTerm}
	AllStatuses = []Status{StatusPending, StatusStarted, StatusStalled, StatusPartiallyDone, StatusDone}
)

// Valid reports whether t is one of the known task types.
func (t TaskType) Valid() bool {
	for _, v := range AllTypes {
		if t == v {
			return true
		}
	}
	return false
}

// Valid reports whether s is one of the known statuses.
func (s Status) Valid() bool {
	for _, v := range AllStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// Field length limits. They mirror the CHECK constraints in the migration.
const (
	maxTitleLen        = 200
	maxDescriptionLen  = 2000
	maxCategoryNameLen = 50
)

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// ValidationError is returned for bad client input; handlers turn it into HTTP 400.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, args ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

// ---------------------------------------------------------------------------
// Stored / returned shapes
// ---------------------------------------------------------------------------

// Category is a label that can be attached to tasks.
type Category struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Color     *string   `json:"color"` // optional "#RRGGBB"
	CreatedAt time.Time `json:"created_at"`
}

// Task is one thing to do. CategoryName is filled from the category table so
// the frontend does not need a second request. IsOverdue is computed, not stored.
//
// Repeating tasks: while a task repeats, RepeatZone holds the IANA timezone its
// days are counted in. When a new day (or week) starts, the stored row is marked
// SupersededAt and a fresh row for the current occurrence takes over. All rows
// of one repeating task share SeriesID. Superseded rows are history: lists and
// summaries leave them out unless asked.
type Task struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Type         TaskType   `json:"type"`
	Status       Status     `json:"status"`
	CategoryID   *int64     `json:"category_id"`
	CategoryName *string    `json:"category_name"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Deadline     *time.Time `json:"deadline"`
	CompletedAt  *time.Time `json:"completed_at"` // set while status is "done"
	RepeatZone   string     `json:"repeat_timezone"`
	SeriesID     *int64     `json:"series_id"`
	SupersededAt *time.Time `json:"superseded_at"`
	IsOverdue    bool       `json:"is_overdue"`
}

// MarkOverdue fills IsOverdue: a task is overdue when its deadline has passed
// and it is not done yet.
func (t *Task) MarkOverdue(now time.Time) {
	t.IsOverdue = t.Deadline != nil && t.Deadline.Before(now) && t.Status != StatusDone
}

// ---------------------------------------------------------------------------
// Optional[T]: tells "field missing" apart from "field set to null"
// ---------------------------------------------------------------------------

// Optional is used in PATCH bodies. After decoding:
//
//	field absent from JSON  -> Set == false  (leave the stored value alone)
//	"field": null           -> Set == true, Value == nil  (clear the value)
//	"field": 5              -> Set == true, Value != nil  (store the value)
type Optional[T any] struct {
	Set   bool
	Value *T
}

// Some returns an Optional that is set to v (handy in tests and Go callers).
func Some[T any](v T) Optional[T] { return Optional[T]{Set: true, Value: &v} }

// UnmarshalJSON is only called when the key is present in the JSON body.
func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// ---------------------------------------------------------------------------
// Task input
// ---------------------------------------------------------------------------

// CreateTaskInput is the body of POST /habtrack/tasks.
type CreateTaskInput struct {
	RepeatZone  string     `json:"repeat_timezone,omitempty"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Type        TaskType   `json:"type"`
	Status      Status     `json:"status"` // optional, defaults to "pending"
	CategoryID  *int64     `json:"category_id"`
	Deadline    *time.Time `json:"deadline"` // RFC 3339, e.g. 2026-12-31T18:00:00Z
}

// Validate cleans the input (trims text, applies defaults) and rejects bad values.
// now is passed in so tests can control the clock.
func (in *CreateTaskInput) Validate(now time.Time) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.RepeatZone = strings.TrimSpace(in.RepeatZone)
	if in.Status == "" {
		in.Status = StatusPending
	}

	if err := validateTitle(in.Title); err != nil {
		return err
	}
	if err := validateDescription(in.Description); err != nil {
		return err
	}
	if !in.Type.Valid() {
		return invalid("type must be one of: daily, weekly, long_term")
	}
	if !in.Status.Valid() {
		return invalid("status must be one of: pending, started, stalled, partially_done, done")
	}
	// Long term tasks only make sense with a target date.
	if in.Type == TypeLongTerm && in.Deadline == nil {
		return invalid("deadline is required for long_term tasks")
	}
	if in.Deadline != nil && in.Deadline.Before(now) {
		return invalid("deadline cannot be in the past")
	}
	var err error
	in.Deadline, err = repeatDeadline(in.RepeatZone, in.Type, in.Deadline, now)
	return err
}

// A nonempty IANA timezone enables repetition in local calendar days.
func repeatDeadline(zone string, typ TaskType, deadline *time.Time, now time.Time) (*time.Time, error) {
	if zone == "" {
		return deadline, nil
	}
	if typ != TypeDaily && typ != TypeWeekly {
		return nil, invalid("only daily or weekly tasks can repeat")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "Local" {
		return nil, invalid("invalid repeat timezone")
	}
	if deadline == nil {
		local := now.In(loc)
		end := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, loc).Add(-time.Second)
		return &end, nil
	}
	return deadline, nil
}

// UpdateTaskInput is the body of PATCH /habtrack/tasks/{id}. Only fields that
// are present in the JSON are changed. An explicit null clears category_id,
// deadline and description; it is rejected for title, type and status.
type UpdateTaskInput struct {
	RepeatZone  *string             `json:"repeat_timezone"`
	Title       Optional[string]    `json:"title"`
	Description Optional[string]    `json:"description"`
	Type        Optional[TaskType]  `json:"type"`
	Status      Optional[Status]    `json:"status"`
	CategoryID  Optional[int64]     `json:"category_id"` // null removes the category
	Deadline    Optional[time.Time] `json:"deadline"`    // null removes the deadline
}

// Apply validates the patch and merges it into task, returning the updated copy.
// It also keeps completed_at in step with status (see setStatus).
func (in UpdateTaskInput) Apply(task Task, now time.Time) (Task, error) {
	if in.Title.Set {
		if in.Title.Value == nil {
			return task, invalid("title cannot be null")
		}
		title := strings.TrimSpace(*in.Title.Value)
		if err := validateTitle(title); err != nil {
			return task, err
		}
		task.Title = title
	}
	if in.Description.Set {
		desc := ""
		if in.Description.Value != nil {
			desc = strings.TrimSpace(*in.Description.Value)
		}
		if err := validateDescription(desc); err != nil {
			return task, err
		}
		task.Description = desc
	}
	if in.Type.Set {
		if in.Type.Value == nil {
			return task, invalid("type cannot be null")
		}
		if !in.Type.Value.Valid() {
			return task, invalid("type must be one of: daily, weekly, long_term")
		}
		task.Type = *in.Type.Value
		if task.Type == TypeLongTerm && in.RepeatZone == nil {
			task.RepeatZone = "" // long term tasks cannot repeat, so stop repeating
		}
	}
	if in.RepeatZone != nil {
		task.RepeatZone = strings.TrimSpace(*in.RepeatZone)
	}
	if in.CategoryID.Set {
		task.CategoryID = in.CategoryID.Value
	}
	if in.Deadline.Set {
		d := in.Deadline.Value
		unchanged := d != nil && task.Deadline != nil && d.Equal(*task.Deadline)
		if d != nil && d.Before(now) && !unchanged {
			return task, invalid("deadline cannot be in the past")
		}
		if d == nil && task.RepeatZone != "" {
			return task, invalid("repeating tasks need a deadline; turn repeat off first")
		}
		task.Deadline = d
	}
	if in.Status.Set {
		if in.Status.Value == nil {
			return task, invalid("status cannot be null")
		}
		if !in.Status.Value.Valid() {
			return task, invalid("status must be one of: pending, started, stalled, partially_done, done")
		}
		task.setStatus(*in.Status.Value, now)
	}

	// Re-check the rules that must hold after every change.
	if task.Type == TypeLongTerm && task.Deadline == nil {
		return task, invalid("deadline is required for long_term tasks")
	}
	if task.SupersededAt != nil && task.RepeatZone != "" {
		return task, invalid("a past occurrence cannot repeat; edit the current one instead")
	}
	var err error
	task.Deadline, err = repeatDeadline(task.RepeatZone, task.Type, task.Deadline, now)
	return task, err
}

// setStatus changes the status and keeps completed_at honest: stamped when the
// task becomes done, cleared when it leaves done, untouched otherwise.
func (t *Task) setStatus(s Status, now time.Time) {
	if s == t.Status {
		return
	}
	switch {
	case s == StatusDone:
		t.CompletedAt = &now
	case t.Status == StatusDone:
		t.CompletedAt = nil
	}
	t.Status = s
}

// StatusInput is the body of PATCH /habtrack/tasks/{id}/status.
type StatusInput struct {
	Status Status `json:"status"`
}

func validateTitle(title string) error {
	if title == "" {
		return invalid("title is required")
	}
	if len([]rune(title)) > maxTitleLen {
		return invalid("title must be at most %d characters", maxTitleLen)
	}
	return nil
}

func validateDescription(desc string) error {
	if len([]rune(desc)) > maxDescriptionLen {
		return invalid("description must be at most %d characters", maxDescriptionLen)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Category input
// ---------------------------------------------------------------------------

// CategoryInput is the body of POST /habtrack/categories and
// PATCH /habtrack/categories/{id}. On PATCH, a missing field is left unchanged.
type CategoryInput struct {
	Name  *string          `json:"name"`
	Color Optional[string] `json:"color"` // null removes the color
}

// validateName checks a (trimmed) category name.
func validateName(name string) error {
	if name == "" {
		return invalid("name is required")
	}
	if len([]rune(name)) > maxCategoryNameLen {
		return invalid("name must be at most %d characters", maxCategoryNameLen)
	}
	return nil
}

// NewCategory trims and validates the name and color of a category about to be
// created. It lets other packages (such as the chat agent) apply the same rules
// as POST /habtrack/categories.
func NewCategory(name string, color *string) (string, *string, error) {
	name = strings.TrimSpace(name)
	if err := validateName(name); err != nil {
		return "", nil, err
	}
	if err := validateColor(color); err != nil {
		return "", nil, err
	}
	return name, color, nil
}

// validateColor checks an optional "#RRGGBB" color.
func validateColor(c *string) error {
	if c != nil && !colorPattern.MatchString(*c) {
		return invalid("color must look like #RRGGBB")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Task list filters
// ---------------------------------------------------------------------------

// TaskFilter narrows GET /habtrack/tasks. A nil/zero field means "no filter".
type TaskFilter struct {
	Type           *TaskType
	Status         *Status
	CategoryID     *int64
	Uncategorized  bool       // only tasks without a category
	DueBefore      *time.Time // deadline <= this
	DueAfter       *time.Time // deadline >= this
	OverdueOnly    bool       // deadline passed and not done
	Search         string     // case-insensitive match on title
	SeriesID       *int64     // only occurrences of one repeating task (includes history)
	IncludeHistory bool       // also return superseded occurrences of repeating tasks
	OpenFirst      bool       // list unfinished tasks before done ones
	NewestFirst    bool       // latest deadline first (for history lists)
	Now            time.Time  // clock for "overdue"; zero means time.Now()
	Limit          int
	Offset         int
}

// now returns the filter's clock, or the real time when none was set.
func (f TaskFilter) now() time.Time {
	if f.Now.IsZero() {
		return time.Now()
	}
	return f.Now
}

// Summary is the dashboard overview returned by GET /habtrack/summary.
type Summary struct {
	Total    int              `json:"total"`
	Overdue  int              `json:"overdue"`
	ByStatus map[Status]int   `json:"by_status"`
	ByType   map[TaskType]int `json:"by_type"`
}

// Sentinel errors returned by a Store; handlers map them to HTTP codes.
var (
	ErrNotFound        = errors.New("not found")
	ErrDuplicateName   = errors.New("a category with that name already exists")
	ErrUnknownCategory = errors.New("category_id does not match any category")
)
