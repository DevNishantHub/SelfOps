package habtrack

import (
	"context"
	"time"
)

// Store is everything the HTTP handlers need from a database. Keeping it as an
// interface lets handler tests use an in-memory fake instead of PostgreSQL.
//
// Implementations return ErrNotFound, ErrDuplicateName or ErrUnknownCategory
// for the matching situations; any other error is treated as a server error.
type Store interface {
	// Tasks
	CreateTask(ctx context.Context, in CreateTaskInput) (Task, error)
	GetTask(ctx context.Context, id int64) (Task, error)
	// ListTasks returns one page of tasks and the total number matching the
	// filter (ignoring Limit and Offset).
	ListTasks(ctx context.Context, f TaskFilter) ([]Task, int, error)
	PatchTask(ctx context.Context, id int64, in UpdateTaskInput, clock func() time.Time) (Task, error)
	DeleteTask(ctx context.Context, id int64) error
	Summary(ctx context.Context, now time.Time) (Summary, error)

	// Categories
	CreateCategory(ctx context.Context, name string, color *string) (Category, error)
	GetCategory(ctx context.Context, id int64) (Category, error)
	ListCategories(ctx context.Context) ([]Category, error)
	PatchCategory(ctx context.Context, id int64, in CategoryInput) (Category, error)
	// DeleteCategory removes the category; its tasks stay, with no category.
	DeleteCategory(ctx context.Context, id int64) error
}
