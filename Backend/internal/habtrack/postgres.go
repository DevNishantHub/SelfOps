package habtrack

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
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
       t.created_at, t.updated_at, t.deadline, t.completed_at, t.repeat_timezone
FROM habtrack_tasks t
LEFT JOIN habtrack_categories c ON c.id = t.category_id`

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface{ Scan(dest ...any) error }

// scanTask reads one row produced by taskSelect.
func scanTask(r rowScanner) (Task, error) {
	var t Task
	err := r.Scan(&t.ID, &t.Title, &t.Description, &t.Type, &t.Status, &t.CategoryID,
		&t.CategoryName, &t.CreatedAt, &t.UpdatedAt, &t.Deadline, &t.CompletedAt, &t.RepeatZone)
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
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO habtrack_tasks (title, description, type, status, category_id, deadline, completed_at, repeat_timezone)
		VALUES ($1, $2, $3, $4, $5, $6, CASE WHEN $4 = 'done' THEN now() END, $7)
		RETURNING id`,
		in.Title, in.Description, in.Type, in.Status, in.CategoryID, in.Deadline, in.RepeatZone).Scan(&id)
	if err != nil {
		return Task{}, mapError(err)
	}
	return s.GetTask(ctx, id)
}

// GetTask returns one task, or ErrNotFound.
func (s *PostgresStore) GetTask(ctx context.Context, id int64) (Task, error) {
	t, err := scanTask(s.db.QueryRowContext(ctx, taskSelect+` WHERE t.id = $1`, id))
	if err != nil {
		return Task{}, mapError(err)
	}
	return t, nil
}

// ListTasks returns tasks matching the filter. Order: tasks with the nearest
// deadline first, tasks without a deadline last, newest first as a tie-breaker.
func (s *PostgresStore) ListTasks(ctx context.Context, f TaskFilter) ([]Task, error) {
	if err := s.advanceRepeats(ctx, time.Now()); err != nil {
		return nil, err
	}
	var (
		where []string
		args  []any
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
		where = append(where, "t.deadline < now() AND t.status <> 'done'")
	}
	if f.Search != "" {
		add("t.title ILIKE '%%' || $%d || '%%'", f.Search)
	}

	query := taskSelect
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, f.Limit, f.Offset)
	query += fmt.Sprintf(" ORDER BY t.deadline ASC NULLS LAST, t.created_at DESC, t.id DESC LIMIT $%d OFFSET $%d",
		len(args)-1, len(args))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now()
	tasks := []Task{} // empty slice, so JSON shows [] and not null
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		t.MarkOverdue(now)
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (s *PostgresStore) PatchTask(ctx context.Context, id int64, in UpdateTaskInput, clock func() time.Time) (Task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	current, err := scanTask(tx.QueryRowContext(ctx, taskSelect+" WHERE t.id = $1 FOR UPDATE OF t", id))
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
		WHERE id = $1`,
		t.ID, t.Title, t.Description, t.Type, t.Status, t.CategoryID, t.Deadline, t.CompletedAt, t.RepeatZone)
	if err != nil {
		return Task{}, mapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Task{}, ErrNotFound
	}
	saved, err := scanTask(tx.QueryRowContext(ctx, taskSelect+" WHERE t.id = $1", id))
	if err != nil {
		return Task{}, err
	}
	return saved, tx.Commit()
}

// DeleteTask removes a task, or returns ErrNotFound.
func (s *PostgresStore) DeleteTask(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM habtrack_tasks WHERE id = $1`, id)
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
	if err := s.advanceRepeats(ctx, now); err != nil {
		return Summary{}, err
	}
	sum := Summary{ByStatus: map[Status]int{}, ByType: map[TaskType]int{}}
	for _, st := range AllStatuses {
		sum.ByStatus[st] = 0
	}
	for _, ty := range AllTypes {
		sum.ByType[ty] = 0
	}

	rows, err := s.db.QueryContext(ctx, `SELECT status, type, count(*) FROM habtrack_tasks GROUP BY status, type`)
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
		`SELECT count(*) FROM habtrack_tasks WHERE deadline < $1 AND status <> 'done'`, now).Scan(&sum.Overdue)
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
	c, err := scanCategory(s.db.QueryRowContext(ctx, `
		INSERT INTO habtrack_categories (name, color) VALUES ($1, $2)
		RETURNING id, name, color, created_at`, name, color))
	if err != nil {
		return Category{}, mapError(err)
	}
	return c, nil
}

// GetCategory returns one category, or ErrNotFound.
func (s *PostgresStore) GetCategory(ctx context.Context, id int64) (Category, error) {
	c, err := scanCategory(s.db.QueryRowContext(ctx, categorySelect+` WHERE id = $1`, id))
	if err != nil {
		return Category{}, mapError(err)
	}
	return c, nil
}

// ListCategories returns all categories ordered by name.
func (s *PostgresStore) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, categorySelect+` ORDER BY lower(name)`)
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
	updated, err := scanCategory(s.db.QueryRowContext(ctx, `
		UPDATE habtrack_categories SET name = COALESCE($2, name), color = CASE WHEN $3 THEN $4 ELSE color END WHERE id = $1
		RETURNING id, name, color, created_at`, id, in.Name, in.Color.Set, in.Color.Value))
	if err != nil {
		return Category{}, mapError(err)
	}
	return updated, nil
}

// DeleteCategory removes a category; the database clears it from its tasks.
func (s *PostgresStore) DeleteCategory(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM habtrack_categories WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Lock the current occurrence before advancing it. The statement atomically moves
// the repeat setting to the latest occurrence, keeping historical rows intact.
func (s *PostgresStore) advanceRepeats(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
 WITH due AS MATERIALIZED (
   SELECT *, deadline AT TIME ZONE NULLIF(repeat_timezone,'') AS local_due,
          ($1::timestamptz AT TIME ZONE NULLIF(repeat_timezone,''))::date AS today,
          CASE type WHEN 'weekly' THEN 7 ELSE 1 END AS days
   FROM habtrack_tasks
   WHERE repeat_timezone <> '' AND
     (deadline AT TIME ZONE NULLIF(repeat_timezone,''))::date +
       CASE type WHEN 'weekly' THEN 7 ELSE 1 END <=
       ($1::timestamptz AT TIME ZONE NULLIF(repeat_timezone,''))::date
   ORDER BY id FOR UPDATE
 ), retired AS (
   UPDATE habtrack_tasks t SET repeat_timezone='', updated_at=now()
   FROM due WHERE t.id=due.id RETURNING t.id
 )
 INSERT INTO habtrack_tasks(title,description,type,category_id,deadline,repeat_timezone)
 SELECT d.title,d.description,d.type,d.category_id,
        (d.local_due + n * interval '1 day') AT TIME ZONE d.repeat_timezone,
        CASE WHEN n+d.days > d.today-d.local_due::date THEN d.repeat_timezone ELSE '' END
 FROM due d JOIN retired USING(id)
 CROSS JOIN LATERAL generate_series(d.days,d.today-d.local_due::date,d.days) n`, now)
	return err
}
