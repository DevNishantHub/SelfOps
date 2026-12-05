package habtrack

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Paging defaults for GET /habtrack/tasks.
const (
	defaultLimit = 50
	maxLimit     = 200
)

// Handler serves the HabTrack HTTP API on top of a Store.
type Handler struct {
	store Store
	now   func() time.Time // replaceable clock, so tests are deterministic
}

// NewHandler builds a Handler that uses the real clock.
func NewHandler(store Store) *Handler {
	return &Handler{store: store, now: time.Now}
}

// Register adds every HabTrack route to mux. All routes live under /habtrack.
//
//	Tasks
//	  POST   /habtrack/tasks              create a task
//	  GET    /habtrack/tasks              list tasks (filters: see listTasks)
//	  GET    /habtrack/tasks/{id}         get one task
//	  PATCH  /habtrack/tasks/{id}         edit any fields of a task
//	  PATCH  /habtrack/tasks/{id}/status  change only the status
//	  DELETE /habtrack/tasks/{id}         delete a task
//	Categories
//	  POST   /habtrack/categories         create a category
//	  GET    /habtrack/categories         list categories
//	  GET    /habtrack/categories/{id}    get one category
//	  PATCH  /habtrack/categories/{id}    rename / recolor a category
//	  DELETE /habtrack/categories/{id}    delete (its tasks stay, uncategorized)
//	Extras
//	  GET    /habtrack/summary            counts by status/type + overdue count
//	  GET    /habtrack/options            allowed task types and statuses
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /habtrack/tasks", h.createTask)
	mux.HandleFunc("GET /habtrack/tasks", h.listTasks)
	mux.HandleFunc("GET /habtrack/tasks/{id}", h.getTask)
	mux.HandleFunc("PATCH /habtrack/tasks/{id}", h.updateTask)
	mux.HandleFunc("PATCH /habtrack/tasks/{id}/status", h.updateTaskStatus)
	mux.HandleFunc("DELETE /habtrack/tasks/{id}", h.deleteTask)

	mux.HandleFunc("POST /habtrack/categories", h.createCategory)
	mux.HandleFunc("GET /habtrack/categories", h.listCategories)
	mux.HandleFunc("GET /habtrack/categories/{id}", h.getCategory)
	mux.HandleFunc("PATCH /habtrack/categories/{id}", h.updateCategory)
	mux.HandleFunc("DELETE /habtrack/categories/{id}", h.deleteCategory)

	mux.HandleFunc("GET /habtrack/summary", h.summary)
	mux.HandleFunc("GET /habtrack/options", h.options)
}

// pathID reads the {id} part of the URL. On failure it writes a 400 and returns false.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id must be a positive number")
		return 0, false
	}
	return id, true
}

// ---------------------------------------------------------------------------
// Task handlers
// ---------------------------------------------------------------------------

// createTask handles POST /habtrack/tasks. Required: title, type. Optional:
// description, status (default pending), category_id, deadline (required for
// long_term). created_at is set automatically.
func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	var in CreateTaskInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeStoreError(w, err)
		return
	}
	if err := in.Validate(h.now()); err != nil {
		writeStoreError(w, err)
		return
	}
	task, err := h.store.CreateTask(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	task.MarkOverdue(h.now())
	writeJSON(w, http.StatusCreated, task)
}

// listTasks handles GET /habtrack/tasks. All query parameters are optional:
//
//	type=daily|weekly|long_term     status=pending|started|stalled|partially_done|done
//	category_id=3                   uncategorized=true
//	due_before=<RFC3339>            due_after=<RFC3339>
//	overdue=true                    q=<text in title>
//	series_id=7                     include_history=true
//	open_first=true                 newest_first=true
//	limit=50 (max 200)   offset=0
//
// The total number of matches is sent in the X-Total-Count header. Past
// occurrences of repeating tasks are left out unless include_history=true or
// series_id is given.
func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	f, err := parseTaskFilter(r)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	f.Now = h.now()
	tasks, total, err := h.store.ListTasks(r.Context(), f)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	writeJSON(w, http.StatusOK, tasks)
}

// parseTaskFilter turns URL query parameters into a TaskFilter, rejecting bad values.
func parseTaskFilter(r *http.Request) (TaskFilter, error) {
	q := r.URL.Query()
	f := TaskFilter{
		Search: strings.TrimSpace(q.Get("q")),
		Limit:  defaultLimit,
	}

	if v := q.Get("type"); v != "" {
		t := TaskType(v)
		if !t.Valid() {
			return f, invalid("type must be one of: daily, weekly, long_term")
		}
		f.Type = &t
	}
	if v := q.Get("status"); v != "" {
		s := Status(v)
		if !s.Valid() {
			return f, invalid("status must be one of: pending, started, stalled, partially_done, done")
		}
		f.Status = &s
	}
	if v := q.Get("category_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return f, invalid("category_id must be a positive number")
		}
		f.CategoryID = &id
	}
	var err error
	if f.Uncategorized, err = parseBool(q.Get("uncategorized"), "uncategorized"); err != nil {
		return f, err
	}
	if f.OverdueOnly, err = parseBool(q.Get("overdue"), "overdue"); err != nil {
		return f, err
	}
	if f.DueBefore, err = parseTime(q.Get("due_before"), "due_before"); err != nil {
		return f, err
	}
	if f.DueAfter, err = parseTime(q.Get("due_after"), "due_after"); err != nil {
		return f, err
	}
	if f.IncludeHistory, err = parseBool(q.Get("include_history"), "include_history"); err != nil {
		return f, err
	}
	if f.OpenFirst, err = parseBool(q.Get("open_first"), "open_first"); err != nil {
		return f, err
	}
	if f.NewestFirst, err = parseBool(q.Get("newest_first"), "newest_first"); err != nil {
		return f, err
	}
	if v := q.Get("series_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return f, invalid("series_id must be a positive number")
		}
		f.SeriesID = &id
	}
	if f.CategoryID != nil && f.Uncategorized {
		return f, invalid("category_id and uncategorized cannot be combined")
	}

	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return f, invalid("limit must be between 1 and %d", maxLimit)
		}
		f.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, invalid("offset must be 0 or more")
		}
		f.Offset = n
	}
	return f, nil
}

// parseBool reads an optional "true"/"false" query value (empty means false).
func parseBool(v, name string) (bool, error) {
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, invalid("%s must be true or false", name)
	}
	return b, nil
}

// parseTime reads an optional RFC 3339 timestamp (empty means "not given").
func parseTime(v, name string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, invalid("%s must be an RFC 3339 time, e.g. 2026-12-31T18:00:00Z", name)
	}
	return &t, nil
}

// getTask handles GET /habtrack/tasks/{id}.
func (h *Handler) getTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	task, err := h.store.GetTask(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	task.MarkOverdue(h.now())
	writeJSON(w, http.StatusOK, task)
}

// updateTask handles PATCH /habtrack/tasks/{id}. Only the fields present in the
// body change. Send "category_id": null or "deadline": null to clear them.
func (h *Handler) updateTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in UpdateTaskInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeStoreError(w, err)
		return
	}

	saved, err := h.store.PatchTask(r.Context(), id, in, h.now)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	saved.MarkOverdue(h.now())
	writeJSON(w, http.StatusOK, saved)
}

// updateTaskStatus handles PATCH /habtrack/tasks/{id}/status, a shortcut for the
// common "just change the status" action (e.g. ticking a task off).
func (h *Handler) updateTaskStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in StatusInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeStoreError(w, err)
		return
	}
	if !in.Status.Valid() {
		writeStoreError(w, invalid("status must be one of: pending, started, stalled, partially_done, done"))
		return
	}

	saved, err := h.store.PatchTask(r.Context(), id, UpdateTaskInput{Status: Some(in.Status)}, h.now)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	saved.MarkOverdue(h.now())
	writeJSON(w, http.StatusOK, saved)
}

// deleteTask handles DELETE /habtrack/tasks/{id}. Responds 204 with no body.
func (h *Handler) deleteTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteTask(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Category handlers
// ---------------------------------------------------------------------------

// createCategory handles POST /habtrack/categories. Required: name.
// Optional: color as "#RRGGBB".
func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	var in CategoryInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeStoreError(w, err)
		return
	}
	name := ""
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if err := validateName(name); err != nil {
		writeStoreError(w, err)
		return
	}
	if err := validateColor(in.Color.Value); err != nil {
		writeStoreError(w, err)
		return
	}
	cat, err := h.store.CreateCategory(r.Context(), name, in.Color.Value)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, cat)
}

// listCategories handles GET /habtrack/categories.
func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := h.store.ListCategories(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cats)
}

// getCategory handles GET /habtrack/categories/{id}.
func (h *Handler) getCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	cat, err := h.store.GetCategory(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

// updateCategory handles PATCH /habtrack/categories/{id}. Missing fields are
// left unchanged; "color": null removes the color.
func (h *Handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in CategoryInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeStoreError(w, err)
		return
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if err := validateName(name); err != nil {
			writeStoreError(w, err)
			return
		}
		in.Name = &name
	}
	if in.Color.Set {
		if err := validateColor(in.Color.Value); err != nil {
			writeStoreError(w, err)
			return
		}

	}
	saved, err := h.store.PatchCategory(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// deleteCategory handles DELETE /habtrack/categories/{id}. Tasks that used the
// category are kept and become uncategorized. Responds 204 with no body.
func (h *Handler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteCategory(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Extras
// ---------------------------------------------------------------------------

// summary handles GET /habtrack/summary: totals for the dashboard.
func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	sum, err := h.store.Summary(r.Context(), h.now())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// options handles GET /habtrack/options: the allowed values for the type and
// status fields, so the frontend can build dropdowns without hard-coding them.
func (h *Handler) options(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"types":    AllTypes,
		"statuses": AllStatuses,
	})
}
