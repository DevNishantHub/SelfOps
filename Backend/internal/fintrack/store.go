package fintrack

import "context"

// Repo is the database access for one kind of record. Every FinTrack record
// (category, account, income, expense, investment, saving) is listed, created,
// replaced and deleted the same way, so one interface and one set of HTTP
// handlers serve them all.
//
// Implementations return ErrNotFound, ErrDuplicateName or ErrUnknownReference
// for the matching situations; any other error is treated as a server error.
type Repo[In, Out any] interface {
	// List returns one page of records (newest first) and the total number
	// matching the filter, ignoring Limit and Offset.
	List(ctx context.Context, f ListFilter) ([]Out, int, error)
	Create(ctx context.Context, in In) (Out, error)
	// Replace overwrites every editable field of record id.
	Replace(ctx context.Context, id int64, in In) (Out, error)
	Delete(ctx context.Context, id int64) error
}

// Store is everything the HTTP handlers need from a database. Keeping it as an
// interface lets handler tests use an in-memory fake instead of PostgreSQL.
type Store interface {
	Categories() Repo[CategoryInput, Category]
	Accounts() Repo[AccountInput, Account]
	Income() Repo[IncomeInput, Income]
	Expenses() Repo[ExpenseInput, Expense]
	Investments() Repo[InvestmentInput, Investment]
	Savings() Repo[SavingInput, Saving]

	// Summary totals the period in q (see SummaryQuery).
	Summary(ctx context.Context, q SummaryQuery) (Summary, error)
}
