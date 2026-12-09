package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/fintrack"
	"github.com/DevNishantHub/SelfOps/Backend/internal/habtrack"
)

// This file defines the tools the model can call (what it sees) and the code
// that runs them (what really happens). Every tool goes through the same
// habtrack rules as the web app, so the chat agent cannot create anything the
// normal forms would reject.
//
// Deliberately missing: deleting tasks or categories. Deleting cannot be
// undone, so it stays a button in the app.

const (
	maxListed  = 50  // most tasks one list_tasks call returns
	defaultTop = 20  // tasks returned when the model gives no limit
	maxSnippet = 200 // characters of a description shown in list results
)

var (
	typeNames   = []any{"daily", "weekly", "long_term"}
	statusNames = []any{"pending", "started", "stalled", "partially_done", "done"}
)

// schema helpers keep the declarations below short.
func obj(required []string, props map[string]any) map[string]any {
	o := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}
func str(desc string) map[string]any  { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any  { return map[string]any{"type": "integer", "description": desc} }
func flag(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }
func oneOf(desc string, values []any) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

const whenHelp = `Date and time as RFC 3339 with the user's UTC offset, for example 2026-12-06T18:00:00+05:30.`

// declarations lists every tool for the model.
func declarations(finance bool) []functionDecl {
	tools := []functionDecl{
		{
			Name:        "create_task",
			Description: "Create a new task. Use when the user asks to add or create something.",
			Parameters: obj([]string{"title", "type"}, map[string]any{
				"title":       str("Short task title, at most 200 characters."),
				"type":        oneOf("daily = do it today, weekly = do it this week, long_term = a bigger goal (needs a deadline).", typeNames),
				"description": str("Optional notes or details."),
				"status":      oneOf("Defaults to pending.", statusNames),
				"category":    str("Name of an existing category. Do not invent names."),
				"deadline":    str(whenHelp + " Required for long_term tasks."),
				"repeat":      flag("true to repeat every day (daily) or every week (weekly). Not for long_term."),
			}),
		},
		{
			Name:        "update_task",
			Description: "Change fields of an existing task, including marking it done. Only send the fields that change. Use list_tasks first if you do not know the id.",
			Parameters: obj([]string{"task_id"}, map[string]any{
				"task_id":        num("The task's id."),
				"title":          str("New title."),
				"description":    str("New notes; an empty string clears them."),
				"type":           oneOf("New type.", typeNames),
				"status":         oneOf("New status.", statusNames),
				"category":       str("Name of an existing category."),
				"clear_category": flag("true to remove the task's category."),
				"deadline":       str(whenHelp),
				"clear_deadline": flag("true to remove the deadline (not allowed for long_term or repeating tasks)."),
				"repeat":         flag("true to start repeating, false to stop repeating."),
			}),
		},
		{
			Name:        "list_tasks",
			Description: "Find tasks. Returns open tasks first. Use it to answer questions about what is planned, due or overdue, and to look up task ids.",
			Parameters: obj(nil, map[string]any{
				"type":        oneOf("Only this type.", typeNames),
				"status":      oneOf("Only this status.", statusNames),
				"category":    str("Only tasks in this category (name)."),
				"overdue":     flag("true for tasks past their deadline and not done."),
				"due_after":   str("Only tasks with a deadline at or after this time. " + whenHelp),
				"due_before":  str("Only tasks with a deadline at or before this time. " + whenHelp),
				"search":      str("Words to look for in the title."),
				"limit":       num("How many to return (default 20, at most 50)."),
				"lookup_only": flag("True only for an internal lookup such as finding an id for an edit."),
			}),
		},
		{
			Name:        "get_task",
			Description: "Get every detail of one task by id.",
			Parameters:  obj([]string{"task_id"}, map[string]any{"task_id": num("The task's id.")}),
		},
		{
			Name:        "get_summary",
			Description: "Counts of all tasks by status and type, and how many are overdue.",
			Parameters: obj(nil, map[string]any{
				"lookup_only": flag("True only for an internal lookup."),
			}),
		},
		{
			Name:        "list_categories",
			Description: "List the existing categories.",
			Parameters:  obj(nil, map[string]any{}),
		},
		{
			Name:        "create_category",
			Description: "Create a new category. Only when the user asks for it or agrees to it.",
			Parameters: obj([]string{"name"}, map[string]any{
				"name":  str("Category name, at most 50 characters."),
				"color": str("Optional color as #RRGGBB."),
			}),
		},
	}
	if finance {
		tools = append(tools, financeDeclarations()...)
	}
	return append(tools, functionDecl{Name: "draft_task", Description: "Prepare an editable task proposal when asked to plan or draft a task. The user saves it in chat.", Parameters: tools[0].Parameters})
}

// Action describes one change the agent made. The web app shows it as a card
// and refreshes its data.
type Action struct {
	Money    map[string]any     `json:"money,omitempty"`
	Kind     string             `json:"kind"` // task_created, task_updated or category_created
	Task     *habtrack.Task     `json:"task,omitempty"`
	Category *habtrack.Category `json:"category,omitempty"`
}

// toolbox runs tool calls for one chat request.
type toolbox struct {
	store   habtrack.Store
	finance fintrack.Store // nil when money tools are off
	now     func() time.Time
	loc     *time.Location // the user's timezone

	categories []habtrack.Category // refreshed when categories change

	refs   map[string][]namedRecord // reference names by collection, valid until the next write
	writes int                      // changes made so far for this chat message
}

// loadCategories reads the current categories (used for name lookups and the prompt).
func (t *toolbox) loadCategories(ctx context.Context) error {
	cats, err := t.store.ListCategories(ctx)
	if err != nil {
		return err
	}
	t.categories = cats
	return nil
}

// call runs one tool. The returned map goes back to the model; a failed call
// returns {"error": "..."} so the model can fix its input or ask the user.
// A non-nil Action means something was changed.
func (t *toolbox) call(ctx context.Context, name string, args map[string]any) (map[string]any, *Action) {
	write := isWrite(name)
	if write {
		if t.writes >= maxWrites {
			return map[string]any{"error": fmt.Sprintf("Too many changes for one message (limit %d). Stop, and tell the user what was done so far.", maxWrites)}, nil
		}
		t.writes++
	}
	result, action, err := t.run(ctx, name, args)
	if write {
		t.refs = nil // names may have changed
	}
	if err != nil {
		var verr *habtrack.ValidationError
		switch {
		case errors.Is(err, fintrack.ErrConflict):
			return map[string]any{"error": "Another change happened at the same moment, so nothing was saved. Ask the user before trying again."}, nil
		case errors.As(err, &verr), errors.Is(err, habtrack.ErrDuplicateName),
			errors.Is(err, habtrack.ErrNotFound), errors.Is(err, habtrack.ErrUnknownCategory),
			errors.Is(err, fintrack.ErrDuplicateName), errors.Is(err, fintrack.ErrNotFound), errors.Is(err, fintrack.ErrUnknownReference), errors.As(err, new(userError)), errors.As(err, new(*fintrack.ValidationError)):
			return map[string]any{"error": err.Error()}, nil
		default:
			log.Printf("chat: tool %s failed: %v", name, err)
			return map[string]any{"error": "The operation could not be confirmed. Check the record before attempting another write.", "unconfirmed": true, "tool": name}, nil
		}
	}
	return result, action
}

// maxWrites caps the changes one chat message may make, so a confused or
// manipulated model cannot loop through the ledger.
const maxWrites = 10

// isWrite reports whether a tool changes stored data. reconcile_account is not
// one: from chat it only prepares a preview that the user must confirm.
func isWrite(name string) bool {
	switch name {
	case "create_task", "update_task", "create_category", "update_record", "set_budget":
		return true
	}
	return strings.HasPrefix(name, "add_")
}

// userError is a problem the model can fix by changing its input.
type userError string

func (e userError) Error() string { return string(e) }

func (t *toolbox) run(ctx context.Context, name string, args map[string]any) (map[string]any, *Action, error) {
	switch name {
	case "create_task", "draft_task":
		return t.createTask(ctx, args, name == "draft_task")
	case "update_task":
		return t.updateTask(ctx, args)
	case "list_tasks":
		r, err := t.listTasks(ctx, args)
		return r, nil, err
	case "get_task":
		r, err := t.getTask(ctx, args)
		return r, nil, err
	case "get_summary":
		s, err := t.store.Summary(ctx, t.now())
		return map[string]any{"summary": s}, nil, err
	case "list_categories":
		if err := t.loadCategories(ctx); err != nil {
			return nil, nil, err
		}
		return map[string]any{"categories": t.categories}, nil, nil
	case "create_category":
		return t.createCategory(ctx, args)
	case "finance_summary":
		r, err := t.financeSummary(ctx, args)
		return r, nil, err
	default:
		if t.finance != nil && (name == "update_record" || name == "set_budget" || strings.HasPrefix(name, "add_")) {
			var result map[string]any
			var action *Action
			err := t.finance.Atomic(ctx, func(store fintrack.Store) error {
				box := *t
				box.finance = store
				var e error
				result, action, e = box.moneyRecord(ctx, name, args)
				return e
			})
			return result, action, err
		}
		return t.moneyRecord(ctx, name, args)
	}
}

// decode copies the model's arguments into a typed struct. Unknown keys are ignored.
func decode(args map[string]any, v any) error {
	b, err := json.Marshal(args)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return userError("invalid arguments: " + err.Error())
	}
	return nil
}

// categoryID finds a category by name, ignoring case.
func (t *toolbox) categoryID(name string) (int64, error) {
	name = strings.TrimSpace(name)
	for _, c := range t.categories {
		if strings.EqualFold(c.Name, name) {
			return c.ID, nil
		}
	}
	names := make([]string, len(t.categories))
	for i, c := range t.categories {
		names[i] = c.Name
	}
	return 0, userError(fmt.Sprintf("no category named %q. Existing categories: [%s]. Ask the user, or use create_category if they want a new one.",
		name, strings.Join(names, ", ")))
}

// parseWhen reads a deadline. A bare date means 18:00 that day, as the system
// prompt promises.
func (t *toolbox) parseWhen(s string) (time.Time, error) { return t.parseWhenAt(s, 18, 0) }

// parseWhenAt reads a date and time. RFC 3339 is expected; a few looser forms
// are accepted as the user's local time, since models sometimes drop the offset.
// A bare date means hour:minute on that day (filters use start or end of day).
func (t *toolbox) parseWhenAt(s string, hour, minute int) (time.Time, error) {
	s = strings.TrimSpace(s)
	if v, err := time.Parse(time.RFC3339, s); err == nil {
		return v, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04"} {
		if v, err := time.ParseInLocation(layout, s, t.loc); err == nil {
			return v, nil
		}
	}
	if v, err := time.ParseInLocation("2006-01-02", s, t.loc); err == nil {
		return time.Date(v.Year(), v.Month(), v.Day(), hour, minute, 0, 0, t.loc), nil
	}
	return time.Time{}, userError(fmt.Sprintf("could not read %q as a date and time; use RFC 3339, e.g. 2026-12-06T18:00:00+05:30", s))
}

func (t *toolbox) zone() string {
	if name := t.loc.String(); name != "" && name != "Local" {
		return name
	}
	return "UTC"
}

type createArgs struct {
	Title       string `json:"title"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Category    string `json:"category"`
	Deadline    string `json:"deadline"`
	Repeat      bool   `json:"repeat"`
}

func (t *toolbox) createTask(ctx context.Context, args map[string]any, draft bool) (map[string]any, *Action, error) {
	var a createArgs
	if err := decode(args, &a); err != nil {
		return nil, nil, err
	}
	in := habtrack.CreateTaskInput{
		Title:       a.Title,
		Description: a.Description,
		Type:        habtrack.TaskType(a.Type),
		Status:      habtrack.Status(a.Status),
	}
	if a.Category != "" {
		id, err := t.categoryID(a.Category)
		if err != nil {
			return nil, nil, err
		}
		in.CategoryID = &id
	}
	if a.Deadline != "" {
		d, err := t.parseWhen(a.Deadline)
		if err != nil {
			return nil, nil, err
		}
		in.Deadline = &d
	}
	if a.Repeat {
		in.RepeatZone = t.zone()
	}
	now := t.now()
	if err := in.Validate(now); err != nil {
		return nil, nil, err
	}
	if draft {
		return map[string]any{"draft": in}, nil, nil
	}
	task, err := t.store.CreateTask(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	task.MarkOverdue(now)
	return map[string]any{"created": brief(task)}, &Action{Kind: "task_created", Task: &task}, nil
}

type updateArgs struct {
	TaskID        int64   `json:"task_id"`
	Title         *string `json:"title"`
	Description   *string `json:"description"`
	Type          *string `json:"type"`
	Status        *string `json:"status"`
	Category      *string `json:"category"`
	ClearCategory bool    `json:"clear_category"`
	Deadline      *string `json:"deadline"`
	ClearDeadline bool    `json:"clear_deadline"`
	Repeat        *bool   `json:"repeat"`
}

func (t *toolbox) updateTask(ctx context.Context, args map[string]any) (map[string]any, *Action, error) {
	var a updateArgs
	if err := decode(args, &a); err != nil {
		return nil, nil, err
	}
	if a.TaskID <= 0 {
		return nil, nil, userError("task_id is required")
	}
	var in habtrack.UpdateTaskInput
	if a.Title != nil {
		in.Title = habtrack.Some(*a.Title)
	}
	if a.Description != nil {
		in.Description = habtrack.Some(*a.Description)
	}
	if a.Type != nil {
		in.Type = habtrack.Some(habtrack.TaskType(*a.Type))
	}
	if a.Status != nil {
		in.Status = habtrack.Some(habtrack.Status(*a.Status))
	}
	switch {
	case a.ClearCategory:
		in.CategoryID = habtrack.Optional[int64]{Set: true}
	case a.Category != nil && strings.TrimSpace(*a.Category) != "":
		id, err := t.categoryID(*a.Category)
		if err != nil {
			return nil, nil, err
		}
		in.CategoryID = habtrack.Some(id)
	}
	switch {
	case a.ClearDeadline:
		in.Deadline = habtrack.Optional[time.Time]{Set: true}
	case a.Deadline != nil && strings.TrimSpace(*a.Deadline) != "":
		d, err := t.parseWhen(*a.Deadline)
		if err != nil {
			return nil, nil, err
		}
		in.Deadline = habtrack.Some(d)
	}
	if a.Repeat != nil {
		zone := ""
		if *a.Repeat {
			zone = t.zone()
		}
		in.RepeatZone = &zone
	}
	now := t.now()
	task, err := t.store.PatchTask(ctx, a.TaskID, in, t.now)
	if err != nil {
		return nil, nil, err
	}
	task.MarkOverdue(now)
	return map[string]any{"updated": brief(task)}, &Action{Kind: "task_updated", Task: &task}, nil
}

type listArgs struct {
	Type      string `json:"type"`
	Status    string `json:"status"`
	Category  string `json:"category"`
	Overdue   bool   `json:"overdue"`
	DueAfter  string `json:"due_after"`
	DueBefore string `json:"due_before"`
	Search    string `json:"search"`
	Limit     int    `json:"limit"`
}

func (t *toolbox) listTasks(ctx context.Context, args map[string]any) (map[string]any, error) {
	var a listArgs
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	now := t.now()
	f := habtrack.TaskFilter{
		OverdueOnly: a.Overdue,
		Search:      strings.TrimSpace(a.Search),
		OpenFirst:   true,
		Now:         now,
		Limit:       a.Limit,
	}
	if f.Limit <= 0 {
		f.Limit = defaultTop
	}
	if f.Limit > maxListed {
		f.Limit = maxListed
	}
	if a.Type != "" {
		ty := habtrack.TaskType(a.Type)
		if !ty.Valid() {
			return nil, userError("type must be one of: daily, weekly, long_term")
		}
		f.Type = &ty
	}
	if a.Status != "" {
		st := habtrack.Status(a.Status)
		if !st.Valid() {
			return nil, userError("status must be one of: pending, started, stalled, partially_done, done")
		}
		f.Status = &st
	}
	if a.Category != "" {
		id, err := t.categoryID(a.Category)
		if err != nil {
			return nil, err
		}
		f.CategoryID = &id
	}
	if a.DueAfter != "" {
		d, err := t.parseWhenAt(a.DueAfter, 0, 0)
		if err != nil {
			return nil, err
		}
		f.DueAfter = &d
	}
	if a.DueBefore != "" {
		d, err := t.parseWhenAt(a.DueBefore, 23, 59)
		if err != nil {
			return nil, err
		}
		f.DueBefore = &d
	}
	tasks, total, err := t.store.ListTasks(ctx, f)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, len(tasks))
	for i, task := range tasks {
		task.MarkOverdue(now)
		rows[i] = brief(task)
	}
	return map[string]any{"total_matching": total, "returned": len(rows), "tasks": rows}, nil
}

func (t *toolbox) getTask(ctx context.Context, args map[string]any) (map[string]any, error) {
	var a struct {
		TaskID int64 `json:"task_id"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	task, err := t.store.GetTask(ctx, a.TaskID)
	if err != nil {
		return nil, err
	}
	task.MarkOverdue(t.now())
	return map[string]any{"task": task}, nil
}

func (t *toolbox) createCategory(ctx context.Context, args map[string]any) (map[string]any, *Action, error) {
	var a struct {
		Name  string  `json:"name"`
		Color *string `json:"color"`
	}
	if err := decode(args, &a); err != nil {
		return nil, nil, err
	}
	if a.Color != nil && strings.TrimSpace(*a.Color) == "" {
		a.Color = nil
	}
	name, color, err := habtrack.NewCategory(a.Name, a.Color)
	if err != nil {
		return nil, nil, err
	}
	cat, err := t.store.CreateCategory(ctx, name, color)
	if err != nil {
		return nil, nil, err
	}
	t.categories = append(t.categories, cat)
	return map[string]any{"created": cat}, &Action{Kind: "category_created", Category: &cat}, nil
}

// brief is the compact form of a task sent to the model in lists.
func brief(task habtrack.Task) map[string]any {
	desc := []rune(task.Description)
	snippet := string(desc)
	if len(desc) > maxSnippet {
		snippet = string(desc[:maxSnippet]) + "…"
	}
	m := map[string]any{
		"id":         task.ID,
		"title":      task.Title,
		"type":       task.Type,
		"status":     task.Status,
		"is_overdue": task.IsOverdue,
		"repeats":    task.RepeatZone != "",
	}
	if snippet != "" {
		m["description"] = snippet
	}
	if task.CategoryName != nil {
		m["category"] = *task.CategoryName
	}
	if task.Deadline != nil {
		m["deadline"] = task.Deadline.Format(time.RFC3339)
	}
	return m
}
