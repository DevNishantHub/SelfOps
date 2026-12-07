package fintrack

import (
	"context"
	"errors"
)

var ErrConflict = errors.New("record changed concurrently; reopen it before saving")

// Repo is the database access for one kind of record. Every FinTrack record
// is listed, created, replaced and deleted the same way, so one interface and
// one set of HTTP handlers serve them all.
//
// Implementations return ErrNotFound, ErrDuplicateName, ErrUnknownReference or
// ErrInUse for the matching situations; any other error is treated as a server
// error.
type Repo[In, Out any] interface {
	// List returns one page of records (newest first) and the total number
	// matching the filter, ignoring Limit and Offset.
	List(ctx context.Context, f ListFilter) ([]Out, int, error)
	Create(ctx context.Context, in In) (Out, error)
	Get(ctx context.Context, id int64) (Out, error)
	// Replace overwrites every editable field of record id.
	Replace(ctx context.Context, id int64, in In) (Out, error)
	Delete(ctx context.Context, id int64) error
}

// Reassigner is implemented by repos whose records are used by others
// (categories, income sources). It deletes record id after moving everything
// that uses it to another record, so nothing is silently orphaned.
//
//   - to != nil: move users of id to record *to, then delete id.
//   - to == nil and orphan: delete id and leave its users without one (only
//     categories allow this; the expenses become uncategorized).
//   - to == nil and not orphan: delete only if nothing uses id, else ErrInUse.
type Reassigner interface {
	DeleteReassign(ctx context.Context, id int64, to *int64, orphan bool) error
}

// Store is everything the HTTP handlers need from a database. Keeping it as an
// interface lets handler tests use an in-memory fake instead of PostgreSQL.
type Store interface {
	Atomic(context.Context, func(Store) error) error
	SetBudget(context.Context, BudgetInput) (Budget, error)
	Categories() Repo[CategoryInput, Category]
	IncomeSources() Repo[IncomeSourceInput, IncomeSource]
	Accounts() Repo[AccountInput, Account]
	Income() Repo[IncomeInput, Income]
	Expenses() Repo[ExpenseInput, Expense]
	Holdings() Repo[HoldingInput, Holding]
	Investments() Repo[InvestmentInput, Investment]
	Savings() Repo[SavingInput, Saving]
	Transfers() Repo[TransferInput, Transfer]
	Budgets() Repo[BudgetInput, Budget]
	Recurring() Repo[RecurringInput, Recurring]

	// Reconcile compares account id with the balance the owner entered, keeps
	// the check, and moves the opening balance so the two match.
	Reconcile(ctx context.Context, id int64, in ReconcileInput) (Reconciliation, error)
	// RunRecurring turns every rule due on or before today (YYYY-MM-DD) into
	// real entries, catching up missed dates, and returns how many it made.
	RunRecurring(ctx context.Context, today string) (int, error)
	// Summary totals the period in q (see SummaryQuery).
	Summary(ctx context.Context, q SummaryQuery) (Summary, error)
}
