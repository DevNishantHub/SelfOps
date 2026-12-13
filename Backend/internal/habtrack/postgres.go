package habtrack

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/DevNishantHub/SelfOps/Backend/internal/userctx"
)

// Postgres error codes we translate into friendly errors.
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

// PostgresStore is the Store implementation that talks to PostgreSQL.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgresStore wraps an open database handle.
func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

// taskSelect is the shared SELECT used by every task query. The LEFT JOIN
// fetches the category name so tasks come back self-contained.
const taskSelect = `
SELECT t.id, t.title, t.description, t.type, t.status, t.category_id, c.name,
       t.created_at, t.updated_at, t.deadline, t.completed_at, t.repeat_timezone,
       t.series_id, t.superseded_at
FROM habtrack_tasks t
LEFT JOIN habtrack_categories c ON c.id = t.category_id`

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface{ Scan(dest ...any) error }

// scanTask reads one row produced by taskSelect.
func scanTask(r rowScanner) (Task, error) {
	var t Task
	err := r.Scan(&t.ID, &t.Title, &t.Description, &t.Type, &t.Status, &t.CategoryID,
		&t.CategoryName, &t.CreatedAt, &t.UpdatedAt, &t.Deadline, &t.CompletedAt, &t.RepeatZone,
		&t.SeriesID, &t.SupersededAt)
	return t, err
}

// mapError converts low-level database errors into the package's sentinel errors.
func mapError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgUniqueViolation:
			return ErrDuplicateName
		case pgForeignKeyViolation:
			return ErrUnknownCategory
		}
	}
	return err
}

// ---------------------------------------------------------------------------
// Tasks
// ---------------------------------------------------------------------------

// CreateTask inserts a new task. created_at is set by the database.
// A task created directly as "done" gets completed_at stamped immediately.
func (s *PostgresStore) CreateTask(ctx context.Context, in CreateTaskInput) (Task, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Task{}, err
	}
	var id int64
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO habtrack_tasks (title, description, type, status, category_id, deadline, completed_at, repeat_timezone, user_id)
		VALUES ($1, $2, $3, $4, $5, $6, CASE WHEN $4 = 'done' THEN now() END, $7, $8)
		RETURNING id`,
		in.Title, in.Description, in.Type, in.Status, in.CategoryID, in.Deadline, in.RepeatZone, uid).Scan(&id)
	if err != nil {
		return Task{}, mapError(err)
	}
	return s.GetTask(ctx, id)
}

// GetTask returns one task, or ErrNotFound.
func (s *PostgresStore) GetTask(ctx context.Context, id int64) (Task, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Task{}, err
	}
	t, err := scanTask(s.db.QueryRowContext(ctx, taskSelect+` WHERE t.id = $1 AND t.user_id = $2`, id, uid))
	if err != nil {
		return Task{}, mapError(err)
	}
	return t, nil
}

// escapeLike makes user text match literally inside LIKE/ILIKE, so "50%" or
// "a_b" do not act as wildcards.
func escapeLike(v string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v)
}

// taskWhere builds the WHERE clause (with a leading " WHERE ", or empty) and its
// arguments for a filter. Past occurrences of repeating tasks are hidden unless
// the filter asks for history or for one series.
func taskWhere(f TaskFilter, uid int64) (string, []any) {
	// Placeholder $1 is always the signed-in user: nothing else is ever listed.
	var (
		where = []string{"t.user_id = $1"}
		args  = []any{uid}
	)
	// add appends a condition; the %d placeholder receives the argument position.
	add := func(cond string, arg any) {
		args = append(args, arg)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}

	if f.Type != nil {
		add("t.type = $%d", *f.Type)
	}
	if f.Status != nil {
		add("t.status = $%d", *f.Status)
	}
	if f.CategoryID != nil {
		add("t.category_id = $%d", *f.CategoryID)
	}
	if f.Uncategorized {
		where = append(where, "t.category_id IS NULL")
	}
	if f.DueBefore != nil {
		add("t.deadline <= $%d", *f.DueBefore)
	}
	if f.DueAfter != nil {
		add("t.deadline >= $%d", *f.DueAfter)
	}
	if f.OverdueOnly {
		add("t.status <> 'done' AND t.deadline < $%d", f.now())
	}
	if f.Search != "" {
		add(`t.title ILIKE '%%' || $%d || '%%'`, escapeLike(f.Search))
	}
	if f.SeriesID != nil {
		add("t.series_id = $%d", *f.SeriesID)
	} else if !f.IncludeHistory {
		where = append(where, "t.superseded_at IS NULL")
	}
	return " WHERE " + strings.Join(where, " AND "), args
}

// ListTasks returns one page of tasks matching the filter, plus the total
// number of matches. Order: tasks with the nearest deadline first, tasks
// without a deadline last, newest first as a tie-breaker (optionally with
// finished tasks after unfinished ones).
func (s *PostgresStore) ListTasks(ctx context.Context, f TaskFilter) ([]Task, int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, 0, err
	}
	where, args := taskWhere(f, uid)

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM habtrack_tasks t`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	order := " ORDER BY t.deadline ASC NULLS LAST, t.created_at DESC, t.id DESC"
	if f.NewestFirst {
		order = " ORDER BY t.deadline DESC NULLS LAST, t.id DESC"
	} else if f.OpenFirst {
		order = " ORDER BY (t.status = 'done') ASC, t.deadline ASC NULLS LAST, t.created_at DESC, t.id DESC"
	}
	args = append(args, f.Limit, f.Offset)
	query := taskSelect + where + order + fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	now := f.now()
	tasks := []Task{} // empty slice, so JSON shows [] and not null
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		t.MarkOverdue(now)
		tasks = append(tasks, t)
	}
	return tasks, total, rows.Err()
}

// PatchTask applies a partial update inside one transaction. The row is locked
// so concurrent edits cannot overwrite each other.
func (s *PostgresStore) PatchTask(ctx context.Context, id int64, in UpdateTaskInput, clock func() time.Time) (Task, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Task{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	current, err := scanTask(tx.QueryRowContext(ctx, taskSelect+" WHERE t.id = $1 AND t.user_id = $2 FOR UPDATE OF t", id, uid))
	if err != nil {
		return Task{}, mapError(err)
	}
	t, err := in.Apply(current, clock())
	if err != nil {
		return Task{}, err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE habtrack_tasks
		SET title = $2, description = $3, type = $4, status = $5, category_id = $6,
		    deadline = $7, completed_at = $8, repeat_timezone = $9, updated_at = now()
		WHERE id = $1 AND user_id = $10`,
		t.ID, t.Title, t.Description, t.Type, t.Status, t.CategoryID, t.Deadline, t.CompletedAt, t.RepeatZone, uid)
	if err != nil {
		return Task{}, mapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Task{}, ErrNotFound
	}
	saved, err := scanTask(tx.QueryRowContext(ctx, taskSelect+" WHERE t.id = $1 AND t.user_id = $2", id, uid))
	if err != nil {
		return Task{}, err
	}
	return saved, tx.Commit()
}

// DeleteTask removes a task, or returns ErrNotFound.
func (s *PostgresStore) DeleteTask(ctx context.Context, id int64) error {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM habtrack_tasks WHERE id = $1 AND user_id = $2`, id, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Summary counts tasks by status and by type, plus how many are overdue.
// Every status and type appears in the result, with 0 when none match.
func (s *PostgresStore) Summary(ctx context.Context, now time.Time) (Summary, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Summary{}, err
	}
	sum := Summary{ByStatus: map[Status]int{}, ByType: map[TaskType]int{}}
	for _, st := range AllStatuses {
		sum.ByStatus[st] = 0
	}
	for _, ty := range AllTypes {
		sum.ByType[ty] = 0
	}

	rows, err := s.db.QueryContext(ctx, `SELECT status, type, count(*) FROM habtrack_tasks WHERE superseded_at IS NULL AND user_id = $1 GROUP BY status, type`, uid)
	if err != nil {
		return sum, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			st Status
			ty TaskType
			n  int
		)
		if err := rows.Scan(&st, &ty, &n); err != nil {
			return sum, err
		}
		sum.ByStatus[st] += n
		sum.ByType[ty] += n
		sum.Total += n
	}
	if err := rows.Err(); err != nil {
		return sum, err
	}

	err = s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM habtrack_tasks WHERE superseded_at IS NULL AND deadline < $1 AND status <> 'done' AND user_id = $2`, now, uid).Scan(&sum.Overdue)
	return sum, err
}

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

const categorySelect = `SELECT id, name, color, created_at FROM habtrack_categories`

func scanCategory(r rowScanner) (Category, error) {
	var c Category
	err := r.Scan(&c.ID, &c.Name, &c.Color, &c.CreatedAt)
	return c, err
}

// CreateCategory inserts a category; names are unique ignoring case.
func (s *PostgresStore) CreateCategory(ctx context.Context, name string, color *string) (Category, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Category{}, err
	}
	c, err := scanCategory(s.db.QueryRowContext(ctx, `
		INSERT INTO habtrack_categories (name, color, user_id) VALUES ($1, $2, $3)
		RETURNING id, name, color, created_at`, name, color, uid))
	if err != nil {
		return Category{}, mapError(err)
	}
	return c, nil
}

// GetCategory returns one category, or ErrNotFound.
func (s *PostgresStore) GetCategory(ctx context.Context, id int64) (Category, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Category{}, err
	}
	c, err := scanCategory(s.db.QueryRowContext(ctx, categorySelect+` WHERE id = $1 AND user_id = $2`, id, uid))
	if err != nil {
		return Category{}, mapError(err)
	}
	return c, nil
}

// ListCategories returns all categories ordered by name.
func (s *PostgresStore) ListCategories(ctx context.Context) ([]Category, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, categorySelect+` WHERE user_id = $1 ORDER BY lower(name)`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cats := []Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		cats = append(cats, c)
	}
	return cats, rows.Err()
}

// PatchCategory updates supplied fields of an existing category.
func (s *PostgresStore) PatchCategory(ctx context.Context, id int64, in CategoryInput) (Category, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Category{}, err
	}
	updated, err := scanCategory(s.db.QueryRowContext(ctx, `
		UPDATE habtrack_categories SET name = COALESCE($2, name), color = CASE WHEN $3 THEN $4 ELSE color END
		WHERE id = $1 AND user_id = $5
		RETURNING id, name, color, created_at`, id, in.Name, in.Color.Set, in.Color.Value, uid))
	if err != nil {
		return Category{}, mapError(err)
	}
	return updated, nil
}

// DeleteCategory removes a category; the database clears it from its tasks.
func (s *PostgresStore) DeleteCategory(ctx context.Context, id int64) error {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM habtrack_categories WHERE id = $1 AND user_id = $2`, id, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AdvanceRepeats starts the next occurrence of every repeating task whose
// current occurrence is a full day (or week) old in its own timezone.
//
// For each such task, in one atomic statement, it
//   - marks the old row as superseded (history) and stops it repeating, and
//   - inserts one new pending row for the occurrence that covers today.
//
// Days that were missed while nothing ran are skipped rather than created, so
// being away for a month never produces a month of overdue copies. Running it
// again is harmless.
func (s *PostgresStore) AdvanceRepeats(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, advanceRepeatsSQL, now)
	return err
}

// Go accepts Asia/Calcutta, but PostgreSQL installations can omit this alias.
// Use Asia/Kolkata for date arithmetic while preserving the configured name.
const advanceRepeatsSQL = `
WITH due AS MATERIALIZED (
  SELECT t.id, t.user_id, t.title, t.description, t.type, t.category_id, t.repeat_timezone,
         z.calc_timezone,
         COALESCE(t.series_id, t.id) AS series_id,
         t.deadline AT TIME ZONE z.calc_timezone AS local_due,
         CASE t.type WHEN 'weekly' THEN 7 ELSE 1 END AS step,
         ($1::timestamptz AT TIME ZONE z.calc_timezone)::date
           - (t.deadline AT TIME ZONE z.calc_timezone)::date AS gap
  FROM habtrack_tasks t
  CROSS JOIN LATERAL (
    SELECT CASE t.repeat_timezone
      WHEN 'Asia/Calcutta' THEN 'Asia/Kolkata'
      ELSE NULLIF(t.repeat_timezone, '')
    END AS calc_timezone
  ) z
  WHERE t.repeat_timezone <> '' AND t.superseded_at IS NULL
    AND ($1::timestamptz AT TIME ZONE z.calc_timezone)::date
        - (t.deadline AT TIME ZONE z.calc_timezone)::date
        >= CASE t.type WHEN 'weekly' THEN 7 ELSE 1 END
  ORDER BY t.id
  FOR UPDATE OF t
), retired AS (
  UPDATE habtrack_tasks t
  SET repeat_timezone = '', superseded_at = $1::timestamptz, series_id = due.series_id, updated_at = now()
  FROM due WHERE t.id = due.id
  RETURNING t.id
)
INSERT INTO habtrack_tasks (user_id, title, description, type, category_id, deadline, repeat_timezone, series_id)
SELECT d.user_id, d.title, d.description, d.type, d.category_id,
       (d.local_due + (d.gap / d.step * d.step) * interval '1 day') AT TIME ZONE d.calc_timezone,
       d.repeat_timezone, d.series_id
FROM due d JOIN retired r USING (id)`

// RunRepeater advances repeating tasks once straight away and then every
// interval until ctx is cancelled. Errors are logged, never fatal.
func (s *PostgresStore) RunRepeater(ctx context.Context, interval time.Duration, clock func() time.Time) {
	run := func() {
		if err := s.AdvanceRepeats(ctx, clock()); err != nil && ctx.Err() == nil {
			log.Printf("habtrack: advance repeating tasks: %v", err)
		}
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
