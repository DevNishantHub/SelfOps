package fintrack

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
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

// Repositories. Each is a thin view of the same *sql.DB.
func (s *PostgresStore) Categories() Repo[CategoryInput, Category]      { return categoryRepo{s.db} }
func (s *PostgresStore) Accounts() Repo[AccountInput, Account]          { return accountRepo{s.db} }
func (s *PostgresStore) Income() Repo[IncomeInput, Income]              { return incomeRepo{s.db} }
func (s *PostgresStore) Expenses() Repo[ExpenseInput, Expense]          { return expenseRepo{s.db} }
func (s *PostgresStore) Investments() Repo[InvestmentInput, Investment] { return investmentRepo{s.db} }
func (s *PostgresStore) Savings() Repo[SavingInput, Saving]             { return savingRepo{s.db} }

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface{ Scan(dest ...any) error }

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
			return ErrUnknownReference
		}
	}
	return err
}

// nullDate turns "" into SQL NULL, so "no limit" filters need no separate query.
func nullDate(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// querier is satisfied by *sql.DB and *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// collect runs a query and scans every row with scan.
func collect[T any](ctx context.Context, q querier, scan func(rowScanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// listPage runs the page query and the matching count. `where` is a SQL
// condition over the table, using $1 and $2 as the optional from/to dates and
// further placeholders for extra filters, whose values are in extra.
// The page query gets LIMIT and OFFSET as the last two parameters.
func listPage[T any](ctx context.Context, db *sql.DB, scan func(rowScanner) (T, error),
	selectSQL, from, where, order string, f ListFilter, extra ...any) ([]T, int, error) {
	args := append([]any{nullDate(f.From), nullDate(f.To)}, extra...)

	var total int
	if err := db.QueryRowContext(ctx, `SELECT count(*) `+from+` WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	n := len(args)
	pageSQL := selectSQL + ` ` + from + ` WHERE ` + where + ` ORDER BY ` + order +
		` LIMIT $` + strconv.Itoa(n+1) + ` OFFSET $` + strconv.Itoa(n+2)
	items, err := collect(ctx, db, scan, pageSQL, append(args, f.Limit, f.Offset)...)
	return items, total, err
}

// deleteByID removes one row; table is always a constant in this file.
func deleteByID(ctx context.Context, db *sql.DB, table string, id int64) error {
	res, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = $1`, id)
	if err != nil {
		return mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

type categoryRepo struct{ db *sql.DB }

const categorySelect = `SELECT id, name, color, created_at`

func scanCategory(r rowScanner) (Category, error) {
	var c Category
	err := r.Scan(&c.ID, &c.Name, &c.Color, &c.CreatedAt)
	return c, err
}

func (r categoryRepo) List(ctx context.Context, f ListFilter) ([]Category, int, error) {
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM fintrack_categories`).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := collect(ctx, r.db, scanCategory,
		categorySelect+` FROM fintrack_categories ORDER BY lower(name), id LIMIT $1 OFFSET $2`, f.Limit, f.Offset)
	return items, total, err
}

func (r categoryRepo) Create(ctx context.Context, in CategoryInput) (Category, error) {
	c, err := scanCategory(r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_categories (name, color) VALUES ($1, $2) RETURNING id, name, color, created_at`,
		in.Name, in.Color))
	return c, mapError(err)
}

func (r categoryRepo) Replace(ctx context.Context, id int64, in CategoryInput) (Category, error) {
	c, err := scanCategory(r.db.QueryRowContext(ctx,
		`UPDATE fintrack_categories SET name = $2, color = $3 WHERE id = $1 RETURNING id, name, color, created_at`,
		id, in.Name, in.Color))
	return c, mapError(err)
}

func (r categoryRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_categories", id)
}

// ---------------------------------------------------------------------------
// Accounts
// ---------------------------------------------------------------------------

type accountRepo struct{ db *sql.DB }

const accountColumns = `id, name, kind, balance_minor, updated_at`

func scanAccount(r rowScanner) (Account, error) {
	var a Account
	err := r.Scan(&a.ID, &a.Name, &a.Kind, &a.BalanceMinor, &a.UpdatedAt)
	return a, err
}

func (r accountRepo) List(ctx context.Context, f ListFilter) ([]Account, int, error) {
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM fintrack_accounts`).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := collect(ctx, r.db, scanAccount,
		`SELECT `+accountColumns+` FROM fintrack_accounts ORDER BY lower(name), id LIMIT $1 OFFSET $2`, f.Limit, f.Offset)
	return items, total, err
}

func (r accountRepo) Create(ctx context.Context, in AccountInput) (Account, error) {
	a, err := scanAccount(r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_accounts (name, kind, balance_minor) VALUES ($1, $2, $3) RETURNING `+accountColumns,
		in.Name, in.Kind, in.BalanceMinor))
	return a, mapError(err)
}

func (r accountRepo) Replace(ctx context.Context, id int64, in AccountInput) (Account, error) {
	a, err := scanAccount(r.db.QueryRowContext(ctx,
		`UPDATE fintrack_accounts SET name = $2, kind = $3, balance_minor = $4, updated_at = now()
		 WHERE id = $1 RETURNING `+accountColumns,
		id, in.Name, in.Kind, in.BalanceMinor))
	return a, mapError(err)
}

func (r accountRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_accounts", id)
}

// ---------------------------------------------------------------------------
// Income
// ---------------------------------------------------------------------------

type incomeRepo struct{ db *sql.DB }

const incomeColumns = `id, kind, source, amount_minor, to_char(received_on, 'YYYY-MM-DD'), note`

func scanIncome(r rowScanner) (Income, error) {
	var i Income
	err := r.Scan(&i.ID, &i.Kind, &i.Source, &i.AmountMinor, &i.ReceivedOn, &i.Note)
	return i, err
}

func (r incomeRepo) List(ctx context.Context, f ListFilter) ([]Income, int, error) {
	return listPage(ctx, r.db, scanIncome, `SELECT `+incomeColumns, `FROM fintrack_income`,
		`($1::date IS NULL OR received_on >= $1::date) AND ($2::date IS NULL OR received_on <= $2::date)
		 AND ($3 = '' OR kind = $3)`,
		`received_on DESC, id DESC`, f, f.Kind)
}

func (r incomeRepo) Create(ctx context.Context, in IncomeInput) (Income, error) {
	i, err := scanIncome(r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_income (kind, source, amount_minor, received_on, note)
		 VALUES ($1, $2, $3, $4::date, $5) RETURNING `+incomeColumns,
		in.Kind, in.Source, in.AmountMinor, in.ReceivedOn, in.Note))
	return i, mapError(err)
}

func (r incomeRepo) Replace(ctx context.Context, id int64, in IncomeInput) (Income, error) {
	i, err := scanIncome(r.db.QueryRowContext(ctx,
		`UPDATE fintrack_income SET kind = $2, source = $3, amount_minor = $4, received_on = $5::date, note = $6
		 WHERE id = $1 RETURNING `+incomeColumns,
		id, in.Kind, in.Source, in.AmountMinor, in.ReceivedOn, in.Note))
	return i, mapError(err)
}

func (r incomeRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_income", id)
}

// ---------------------------------------------------------------------------
// Expenses
// ---------------------------------------------------------------------------

type expenseRepo struct{ db *sql.DB }

const (
	expenseSelect = `SELECT e.id, e.category_id, c.name, c.color, e.amount_minor,
		to_char(e.spent_on, 'YYYY-MM-DD'), e.note`
	expenseFrom = `FROM fintrack_expenses e LEFT JOIN fintrack_categories c ON c.id = e.category_id`
)

func scanExpense(r rowScanner) (Expense, error) {
	var e Expense
	err := r.Scan(&e.ID, &e.CategoryID, &e.CategoryName, &e.CategoryColor, &e.AmountMinor, &e.SpentOn, &e.Note)
	return e, err
}

func (r expenseRepo) get(ctx context.Context, id int64) (Expense, error) {
	e, err := scanExpense(r.db.QueryRowContext(ctx, expenseSelect+` `+expenseFrom+` WHERE e.id = $1`, id))
	return e, mapError(err)
}

func (r expenseRepo) List(ctx context.Context, f ListFilter) ([]Expense, int, error) {
	return listPage(ctx, r.db, scanExpense, expenseSelect, expenseFrom,
		`($1::date IS NULL OR e.spent_on >= $1::date) AND ($2::date IS NULL OR e.spent_on <= $2::date)
		 AND ($3::bigint IS NULL OR e.category_id = $3::bigint)`,
		`e.spent_on DESC, e.id DESC`, f, f.CategoryID)
}

func (r expenseRepo) Create(ctx context.Context, in ExpenseInput) (Expense, error) {
	var id int64
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_expenses (category_id, amount_minor, spent_on, note)
		 VALUES ($1, $2, $3::date, $4) RETURNING id`,
		in.CategoryID, in.AmountMinor, in.SpentOn, in.Note).Scan(&id)
	if err != nil {
		return Expense{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r expenseRepo) Replace(ctx context.Context, id int64, in ExpenseInput) (Expense, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_expenses SET category_id = $2, amount_minor = $3, spent_on = $4::date, note = $5
		 WHERE id = $1`,
		id, in.CategoryID, in.AmountMinor, in.SpentOn, in.Note)
	if err != nil {
		return Expense{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Expense{}, ErrNotFound
	}
	return r.get(ctx, id)
}

func (r expenseRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_expenses", id)
}

// ---------------------------------------------------------------------------
// Investments
// ---------------------------------------------------------------------------

type investmentRepo struct{ db *sql.DB }

const investmentColumns = `id, name, type, amount_minor, current_value_minor, to_char(invested_on, 'YYYY-MM-DD'), note`

func scanInvestment(r rowScanner) (Investment, error) {
	var v Investment
	err := r.Scan(&v.ID, &v.Name, &v.Type, &v.AmountMinor, &v.CurrentValueMinor, &v.InvestedOn, &v.Note)
	return v, err
}

func (r investmentRepo) List(ctx context.Context, f ListFilter) ([]Investment, int, error) {
	return listPage(ctx, r.db, scanInvestment, `SELECT `+investmentColumns, `FROM fintrack_investments`,
		`($1::date IS NULL OR invested_on >= $1::date) AND ($2::date IS NULL OR invested_on <= $2::date)
		 AND ($3 = '' OR type = $3)`,
		`invested_on DESC, id DESC`, f, f.Type)
}

func (r investmentRepo) Create(ctx context.Context, in InvestmentInput) (Investment, error) {
	v, err := scanInvestment(r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_investments (name, type, amount_minor, current_value_minor, invested_on, note)
		 VALUES ($1, $2, $3, $4, $5::date, $6) RETURNING `+investmentColumns,
		in.Name, in.Type, in.AmountMinor, in.CurrentValueMinor, in.InvestedOn, in.Note))
	return v, mapError(err)
}

func (r investmentRepo) Replace(ctx context.Context, id int64, in InvestmentInput) (Investment, error) {
	v, err := scanInvestment(r.db.QueryRowContext(ctx,
		`UPDATE fintrack_investments SET name = $2, type = $3, amount_minor = $4, current_value_minor = $5,
		        invested_on = $6::date, note = $7
		 WHERE id = $1 RETURNING `+investmentColumns,
		id, in.Name, in.Type, in.AmountMinor, in.CurrentValueMinor, in.InvestedOn, in.Note))
	return v, mapError(err)
}

func (r investmentRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_investments", id)
}

// ---------------------------------------------------------------------------
// Savings
// ---------------------------------------------------------------------------

type savingRepo struct{ db *sql.DB }

const (
	savingSelect = `SELECT s.id, s.account_id, a.name, s.amount_minor, to_char(s.saved_on, 'YYYY-MM-DD'), s.note`
	savingFrom   = `FROM fintrack_savings s LEFT JOIN fintrack_accounts a ON a.id = s.account_id`
)

func scanSaving(r rowScanner) (Saving, error) {
	var s Saving
	err := r.Scan(&s.ID, &s.AccountID, &s.AccountName, &s.AmountMinor, &s.SavedOn, &s.Note)
	return s, err
}

func (r savingRepo) get(ctx context.Context, id int64) (Saving, error) {
	s, err := scanSaving(r.db.QueryRowContext(ctx, savingSelect+` `+savingFrom+` WHERE s.id = $1`, id))
	return s, mapError(err)
}

func (r savingRepo) List(ctx context.Context, f ListFilter) ([]Saving, int, error) {
	return listPage(ctx, r.db, scanSaving, savingSelect, savingFrom,
		`($1::date IS NULL OR s.saved_on >= $1::date) AND ($2::date IS NULL OR s.saved_on <= $2::date)
		 AND ($3::bigint IS NULL OR s.account_id = $3::bigint)`,
		`s.saved_on DESC, s.id DESC`, f, f.AccountID)
}

func (r savingRepo) Create(ctx context.Context, in SavingInput) (Saving, error) {
	var id int64
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_savings (account_id, amount_minor, saved_on, note)
		 VALUES ($1, $2, $3::date, $4) RETURNING id`,
		in.AccountID, in.AmountMinor, in.SavedOn, in.Note).Scan(&id)
	if err != nil {
		return Saving{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r savingRepo) Replace(ctx context.Context, id int64, in SavingInput) (Saving, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_savings SET account_id = $2, amount_minor = $3, saved_on = $4::date, note = $5
		 WHERE id = $1`,
		id, in.AccountID, in.AmountMinor, in.SavedOn, in.Note)
	if err != nil {
		return Saving{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Saving{}, ErrNotFound
	}
	return r.get(ctx, id)
}

func (r savingRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_savings", id)
}

// ---------------------------------------------------------------------------
// Summary
// ---------------------------------------------------------------------------

// Summary totals the period in one read-only transaction, so the numbers on
// the dashboard all describe the same moment.
func (s *PostgresStore) Summary(ctx context.Context, q SummaryQuery) (Summary, error) {
	today, err := time.Parse(dateLayout, q.Today)
	if err != nil {
		today = time.Now()
	}
	out := Summary{From: q.From, To: q.To, Today: today.Format(dateLayout)}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback() // read-only: nothing to commit

	from, to := nullDate(q.From), nullDate(q.To)

	// Money in, split by kind.
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(sum(amount_minor) FILTER (WHERE kind = 'earned'), 0)::bigint,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'other'), 0)::bigint
		FROM fintrack_income
		WHERE ($1::date IS NULL OR received_on >= $1::date) AND ($2::date IS NULL OR received_on <= $2::date)`,
		from, to).Scan(&out.IncomeEarnedMinor, &out.IncomeOtherMinor); err != nil {
		return out, err
	}

	// Money out: expenses, investments, savings.
	sums := []struct {
		dst          *int64
		table, dateC string
	}{
		{&out.ExpenseMinor, "fintrack_expenses", "spent_on"},
		{&out.InvestmentMinor, "fintrack_investments", "invested_on"},
		{&out.SavingMinor, "fintrack_savings", "saved_on"},
	}
	for _, x := range sums { // table and column names are constants above
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(sum(amount_minor), 0)::bigint FROM `+x.table+
				` WHERE ($1::date IS NULL OR `+x.dateC+` >= $1::date) AND ($2::date IS NULL OR `+x.dateC+` <= $2::date)`,
			from, to).Scan(x.dst); err != nil {
			return out, err
		}
	}
	out.Finish()

	// Rough monthly average over the last 12 months, independent of the period.
	var firstExpense sql.NullString
	var windowTotal int64
	if err := tx.QueryRowContext(ctx, `
		SELECT to_char(min(spent_on), 'YYYY-MM-DD'),
		       COALESCE(sum(amount_minor) FILTER (WHERE spent_on >= $1::date AND spent_on <= $2::date), 0)::bigint
		FROM fintrack_expenses`,
		AverageWindowStart(today).Format(dateLayout), today.Format(dateLayout)).Scan(&firstExpense, &windowTotal); err != nil {
		return out, err
	}
	if firstExpense.Valid {
		if first, err := time.Parse(dateLayout, firstExpense.String); err == nil {
			out.AvgMonthlyExpenseMinor = AverageMonthly(windowTotal, first, today)
		}
	}

	// Latest value of all holdings.
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(sum(COALESCE(current_value_minor, amount_minor)), 0)::bigint FROM fintrack_investments`,
	).Scan(&out.InvestmentValueMinor); err != nil {
		return out, err
	}

	// Expenses by category for the period, biggest first.
	if out.ExpenseByCategory, err = collect(ctx, tx, func(r rowScanner) (CategoryTotal, error) {
		var c CategoryTotal
		err := r.Scan(&c.CategoryID, &c.Name, &c.Color, &c.TotalMinor)
		return c, err
	}, `
		SELECT c.id, COALESCE(c.name, 'Uncategorized'), c.color, sum(e.amount_minor)::bigint
		FROM fintrack_expenses e LEFT JOIN fintrack_categories c ON c.id = e.category_id
		WHERE ($1::date IS NULL OR e.spent_on >= $1::date) AND ($2::date IS NULL OR e.spent_on <= $2::date)
		GROUP BY c.id, c.name, c.color
		ORDER BY 4 DESC, 2`, from, to); err != nil {
		return out, err
	}

	// Account balances.
	if out.Accounts, err = collect(ctx, tx, scanAccount,
		`SELECT `+accountColumns+` FROM fintrack_accounts ORDER BY lower(name), id`); err != nil {
		return out, err
	}
	for _, a := range out.Accounts {
		out.BankTotalMinor += a.BalanceMinor
	}
	return out, nil
}
