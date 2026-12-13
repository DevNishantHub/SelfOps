package fintrack

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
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
type connection interface {
	querier
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
}
type transaction struct{ *sql.Tx }

func (transaction) BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error) {
	return nil, errors.New("nested ledger transaction")
}
func (s *PostgresStore) Atomic(ctx context.Context, fn func(Store) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(&PostgresStore{db: transaction{tx}}); err == nil {
		err = tx.Commit()
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "40001" {
		return ErrConflict
	}
	return err
}
func (s *PostgresStore) SetBudget(ctx context.Context, in BudgetInput) (Budget, error) {
	return budgetRepo{s.db}.Set(ctx, in)
}

type PostgresStore struct {
	db connection
}

// NewPostgresStore wraps an open database handle.
func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

// Repositories. Each is a thin view of the same *sql.DB.
func (s *PostgresStore) Categories() Repo[CategoryInput, Category] { return categoryRepo{s.db} }
func (s *PostgresStore) IncomeSources() Repo[IncomeSourceInput, IncomeSource] {
	return sourceRepo{s.db}
}
func (s *PostgresStore) Accounts() Repo[AccountInput, Account]          { return accountRepo{s.db} }
func (s *PostgresStore) Income() Repo[IncomeInput, Income]              { return incomeRepo{s.db} }
func (s *PostgresStore) Expenses() Repo[ExpenseInput, Expense]          { return expenseRepo{s.db} }
func (s *PostgresStore) Holdings() Repo[HoldingInput, Holding]          { return holdingRepo{s.db} }
func (s *PostgresStore) Investments() Repo[InvestmentInput, Investment] { return investmentRepo{s.db} }
func (s *PostgresStore) Savings() Repo[SavingInput, Saving]             { return savingRepo{s.db} }
func (s *PostgresStore) Transfers() Repo[TransferInput, Transfer]       { return transferRepo{s.db} }
func (s *PostgresStore) Budgets() Repo[BudgetInput, Budget]             { return budgetRepo{s.db} }
func (s *PostgresStore) Recurring() Repo[RecurringInput, Recurring]     { return recurringRepo{s.db} }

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
// further placeholders for extra filters, whose values are in extra. userCol
// is the table's user_id column (such as "e.user_id"): only the signed-in
// user's rows are ever counted or listed. The page query gets LIMIT and OFFSET
// as the last two parameters.
func listPage[T any](ctx context.Context, db connection, scan func(rowScanner) (T, error),
	selectSQL, from, where, order, userCol string, f ListFilter, extra ...any) ([]T, int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, 0, err
	}
	args := append([]any{nullDate(f.From), nullDate(f.To)}, extra...)
	args = append(args, uid)
	where = `(` + where + `) AND ` + userCol + ` = $` + strconv.Itoa(len(args))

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

// deleteByID removes one row; table is always a constant in this file. A row
// that other rows still point to (an account with transfers, a holding with
// transactions) is refused with ErrInUse instead of being deleted.
func deleteByID(ctx context.Context, db connection, table string, id int64) error {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = $1 AND user_id = $2`, id, uid)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation {
			return ErrInUse
		}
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

type categoryRepo struct{ db connection }

const categorySelect = `SELECT id, name, color, created_at`

func scanCategory(r rowScanner) (Category, error) {
	var c Category
	err := r.Scan(&c.ID, &c.Name, &c.Color, &c.CreatedAt)
	return c, err
}

func (r categoryRepo) List(ctx context.Context, f ListFilter) ([]Category, int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM fintrack_categories WHERE user_id = $1`, uid).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := collect(ctx, r.db, scanCategory,
		categorySelect+` FROM fintrack_categories WHERE user_id = $3 ORDER BY lower(name), id LIMIT $1 OFFSET $2`, f.Limit, f.Offset, uid)
	return items, total, err
}

func (r categoryRepo) Create(ctx context.Context, in CategoryInput) (Category, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Category{}, err
	}
	c, err := scanCategory(r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_categories (name, color, user_id) VALUES ($1, $2, $3) RETURNING id, name, color, created_at`,
		in.Name, in.Color, uid))
	return c, mapError(err)
}

func (r categoryRepo) Replace(ctx context.Context, id int64, in CategoryInput) (Category, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Category{}, err
	}
	c, err := scanCategory(r.db.QueryRowContext(ctx,
		`UPDATE fintrack_categories SET name = $2, color = $3 WHERE id = $1 AND user_id = $4 RETURNING id, name, color, created_at`,
		id, in.Name, in.Color, uid))
	return c, mapError(err)
}

// Delete refuses a category that expenses, refunds or recurring rules use
// (ErrInUse): use DeleteReassign to move them, or to uncategorize them.
func (r categoryRepo) Delete(ctx context.Context, id int64) error {
	return r.DeleteReassign(ctx, id, nil, false)
}

func (r categoryRepo) DeleteReassign(ctx context.Context, id int64, to *int64, orphan bool) error {
	return reassignDelete(ctx, r.db, reassignPlan{
		table: "fintrack_categories", id: id, to: to, orphan: orphan,
		// Tables whose category_id is moved to the new category.
		moves: []string{"fintrack_expenses", "fintrack_income", "fintrack_recurring"},
		// Where a leftover reference blocks the delete (budgets go with the category).
		blockers: []string{"fintrack_expenses", "fintrack_income", "fintrack_recurring"},
		column:   "category_id",
		after: func(ctx context.Context, tx *sql.Tx, id, to int64) error {
			// Keep the budget on the new category unless it already has one.
			uid, err := userctx.ID(ctx)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `UPDATE fintrack_budgets SET category_id = $2
				WHERE category_id = $1 AND user_id = $3
				  AND NOT EXISTS (SELECT 1 FROM fintrack_budgets WHERE category_id = $2 AND user_id = $3)`, id, to, uid)
			return err
		},
	})
}

// reassignPlan describes how to delete a record that others point to.
type reassignPlan struct {
	table    string
	id       int64
	to       *int64
	orphan   bool
	moves    []string // tables whose `column` is repointed to `to`
	blockers []string // tables that block a delete with no `to` (unless orphan)
	column   string
	check    func(ctx context.Context, tx *sql.Tx, id, to int64) error // optional extra check on the target
	after    func(ctx context.Context, tx *sql.Tx, id, to int64) error
}

// reassignDelete deletes plan.id in one transaction, first moving everything
// that uses it to plan.to (see Reassigner). Table and column names come from
// constants in this file.
func reassignDelete(ctx context.Context, db connection, p reassignPlan) error {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit

	var one int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM `+p.table+` WHERE id = $1 AND user_id = $2 FOR UPDATE`, p.id, uid).Scan(&one); err != nil {
		return mapError(err)
	}
	if p.to != nil {
		if *p.to == p.id {
			return invalid("choose a different one to move the entries to")
		}
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM `+p.table+` WHERE id = $1 AND user_id = $2`, *p.to, uid).Scan(&one); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrUnknownReference
			}
			return err
		}
		if p.check != nil {
			if err := p.check(ctx, tx, p.id, *p.to); err != nil {
				return err
			}
		}
		for _, t := range p.moves {
			if _, err := tx.ExecContext(ctx, `UPDATE `+t+` SET `+p.column+` = $2 WHERE `+p.column+` = $1 AND user_id = $3`, p.id, *p.to, uid); err != nil {
				return mapError(err)
			}
		}
		if p.after != nil {
			if err := p.after(ctx, tx, p.id, *p.to); err != nil {
				return err
			}
		}
	} else if !p.orphan {
		for _, t := range p.blockers {
			var used bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+t+` WHERE `+p.column+` = $1 AND user_id = $2)`, p.id, uid).Scan(&used); err != nil {
				return err
			}
			if used {
				return ErrInUse
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+p.table+` WHERE id = $1 AND user_id = $2`, p.id, uid); err != nil {
		return mapError(err)
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Income sources
// ---------------------------------------------------------------------------

type sourceRepo struct{ db connection }

const sourceColumns = `id, name, kind`

func scanSource(r rowScanner) (IncomeSource, error) {
	var s IncomeSource
	err := r.Scan(&s.ID, &s.Name, &s.Kind)
	return s, err
}

func (r sourceRepo) List(ctx context.Context, f ListFilter) ([]IncomeSource, int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM fintrack_income_sources WHERE ($1 = '' OR kind = $1) AND user_id = $2`, f.Kind, uid).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := collect(ctx, r.db, scanSource,
		`SELECT `+sourceColumns+` FROM fintrack_income_sources WHERE ($1 = '' OR kind = $1) AND user_id = $4
		 ORDER BY lower(name), id LIMIT $2 OFFSET $3`, f.Kind, f.Limit, f.Offset, uid)
	return items, total, err
}

func (r sourceRepo) Create(ctx context.Context, in IncomeSourceInput) (IncomeSource, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return IncomeSource{}, err
	}
	s, err := scanSource(r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_income_sources (name, kind, user_id) VALUES ($1, $2, $3) RETURNING `+sourceColumns, in.Name, in.Kind, uid))
	return s, mapError(err)
}

// Replace renames a source. Changing its kind is refused while income of the
// old kind still uses it.
func (r sourceRepo) Replace(ctx context.Context, id int64, in IncomeSourceInput) (IncomeSource, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return IncomeSource{}, err
	}
	var used bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM fintrack_income i JOIN fintrack_income_sources s ON s.id = i.source_id
		                 WHERE s.id = $1 AND s.kind <> $2 AND s.user_id = $3)`, id, in.Kind, uid).Scan(&used); err != nil {
		return IncomeSource{}, err
	}
	if used {
		return IncomeSource{}, invalid("this source is used by income of the other kind; move that income first")
	}
	s, err := scanSource(r.db.QueryRowContext(ctx,
		`UPDATE fintrack_income_sources SET name = $2, kind = $3 WHERE id = $1 AND user_id = $4 RETURNING `+sourceColumns,
		id, in.Name, in.Kind, uid))
	return s, mapError(err)
}

func (r sourceRepo) Delete(ctx context.Context, id int64) error {
	return r.DeleteReassign(ctx, id, nil, false)
}

func (r sourceRepo) DeleteReassign(ctx context.Context, id int64, to *int64, orphan bool) error {
	if orphan {
		return invalid("an income source cannot be left empty; choose another source to move its income to")
	}
	return reassignDelete(ctx, r.db, reassignPlan{
		table: "fintrack_income_sources", id: id, to: to,
		moves: []string{"fintrack_income", "fintrack_recurring"}, blockers: []string{"fintrack_income", "fintrack_recurring"},
		column: "source_id",
		check: func(ctx context.Context, tx *sql.Tx, id, to int64) error {
			uid, err := userctx.ID(ctx)
			if err != nil {
				return err
			}
			var same bool
			if err := tx.QueryRowContext(ctx,
				`SELECT (SELECT kind FROM fintrack_income_sources WHERE id = $1 AND user_id = $3)
				      = (SELECT kind FROM fintrack_income_sources WHERE id = $2 AND user_id = $3)`,
				id, to, uid).Scan(&same); err != nil {
				return err
			}
			if !same {
				return invalid("move the income to a source of the same kind (earned or other)")
			}
			return nil
		},
	})
}

// checkSource makes sure source id exists and is of the given income kind.
func checkSource(ctx context.Context, q querier, id *int64, kind string) error {
	if id == nil {
		return nil
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return err
	}
	var got string
	if err := q.QueryRowContext(ctx, `SELECT kind FROM fintrack_income_sources WHERE id = $1 AND user_id = $2`, *id, uid).Scan(&got); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnknownReference
		}
		return err
	}
	if got != kind {
		return invalid("that source is for %s income; pick one of the right kind", got)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Accounts
// ---------------------------------------------------------------------------

type accountRepo struct{ db connection }

// accountMovement is the SQL for everything linked to account a: money in
// minus money out. Credit cards and loans use the same maths: spending on a
// card makes its balance more negative, paying it (a transfer in) raises it.
const accountMovement = `
	  COALESCE((SELECT sum(amount_minor) FROM fintrack_income    WHERE account_id = a.id), 0)::bigint
	- COALESCE((SELECT sum(amount_minor) FROM fintrack_expenses  WHERE account_id = a.id), 0)::bigint
	+ COALESCE((SELECT sum(CASE WHEN kind = 'sell' THEN amount_minor ELSE -amount_minor END)
	                                         FROM fintrack_investments WHERE account_id = a.id), 0)::bigint
	+ COALESCE((SELECT sum(amount_minor) FROM fintrack_savings   WHERE account_id = a.id), 0)::bigint
	- COALESCE((SELECT sum(amount_minor) FROM fintrack_savings   WHERE from_account_id = a.id), 0)::bigint
	+ COALESCE((SELECT sum(amount_minor) FROM fintrack_transfers WHERE to_account_id = a.id), 0)::bigint
	- COALESCE((SELECT sum(amount_minor) FROM fintrack_transfers WHERE from_account_id = a.id), 0)::bigint`

const accountSelect = `SELECT a.id, a.name, a.kind, a.opening_balance_minor,
	a.opening_balance_minor + (` + accountMovement + `) AS balance_minor,
	a.updated_at, lc.checked_on, lc.drift_minor
	FROM fintrack_accounts a
	LEFT JOIN LATERAL (
		SELECT to_char(checked_on, 'YYYY-MM-DD') AS checked_on, drift_minor
		  FROM fintrack_account_checks WHERE account_id = a.id ORDER BY id DESC LIMIT 1
	) lc ON true`

func scanAccount(r rowScanner) (Account, error) {
	var a Account
	err := r.Scan(&a.ID, &a.Name, &a.Kind, &a.OpeningBalanceMinor, &a.BalanceMinor, &a.UpdatedAt, &a.LastCheckedOn, &a.LastDriftMinor)
	a.Liability = IsLiability(a.Kind)
	if a.Liability {
		// Stored negative (money owed); shown to the owner as the amount owed.
		a.OpeningBalanceMinor = -a.OpeningBalanceMinor
		if a.LastDriftMinor != nil {
			d := -*a.LastDriftMinor
			a.LastDriftMinor = &d
		}
	}
	return a, err
}

// storedOpening is the opening balance as stored: owed amounts are negative.
func storedOpening(kind string, v int64) int64 {
	if IsLiability(kind) {
		return -v
	}
	return v
}

func (r accountRepo) get(ctx context.Context, q querier, id int64) (Account, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Account{}, err
	}
	a, err := scanAccount(q.QueryRowContext(ctx, accountSelect+` WHERE a.id = $1 AND a.user_id = $2`, id, uid))
	return a, mapError(err)
}

func (r accountRepo) List(ctx context.Context, f ListFilter) ([]Account, int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM fintrack_accounts WHERE user_id = $1`, uid).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := collect(ctx, r.db, scanAccount,
		accountSelect+` WHERE a.user_id = $3 ORDER BY lower(a.name), a.id LIMIT $1 OFFSET $2`, f.Limit, f.Offset, uid)
	return items, total, err
}

func (r accountRepo) Create(ctx context.Context, in AccountInput) (Account, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Account{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_accounts (name, kind, opening_balance_minor, user_id) VALUES ($1, $2, $3, $4) RETURNING id`,
		in.Name, in.Kind, storedOpening(in.Kind, in.OpeningBalanceMinor), uid).Scan(&id)
	if err != nil {
		return Account{}, mapError(err)
	}
	return r.get(ctx, r.db, id)
}

func (r accountRepo) Replace(ctx context.Context, id int64, in AccountInput) (Account, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Account{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_accounts SET name = $2, kind = $3, opening_balance_minor = $4, updated_at = now() WHERE id = $1 AND user_id = $5`,
		id, in.Name, in.Kind, storedOpening(in.Kind, in.OpeningBalanceMinor), uid)
	if err != nil {
		return Account{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Account{}, ErrNotFound
	}
	return r.get(ctx, r.db, id)
}

func (r accountRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_accounts", id)
}

// Reconcile implements Store.Reconcile.
func (s *PostgresStore) Reconcile(ctx context.Context, id int64, in ReconcileInput) (Reconciliation, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Reconciliation{}, err
	}
	repo := accountRepo{s.db}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Reconciliation{}, err
	}
	defer tx.Rollback()

	var one int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM fintrack_accounts WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, uid).Scan(&one); err != nil {
		return Reconciliation{}, mapError(err)
	}
	acc, err := repo.get(ctx, tx, id)
	if err != nil {
		return Reconciliation{}, err
	}
	entered := storedOpening(acc.Kind, in.BalanceMinor) // signed, like the balance
	drift := entered - acc.BalanceMinor
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO fintrack_account_checks (account_id, checked_on, expected_minor, entered_minor, drift_minor, user_id)
		 VALUES ($1, $2::date, $3, $4, $5, $6)`, id, in.CheckedOn, acc.BalanceMinor, entered, drift, uid); err != nil {
		return Reconciliation{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE fintrack_accounts SET opening_balance_minor = opening_balance_minor + $2, updated_at = now() WHERE id = $1 AND user_id = $3`,
		id, drift, uid); err != nil {
		return Reconciliation{}, err
	}
	out := Reconciliation{ExpectedMinor: acc.BalanceMinor, EnteredMinor: entered, DriftMinor: drift}
	if out.Account, err = repo.get(ctx, tx, id); err != nil {
		return Reconciliation{}, err
	}
	if err := tx.Commit(); err != nil {
		return Reconciliation{}, err
	}
	if acc.Liability { // report owed amounts, as the owner typed them
		out.ExpectedMinor, out.EnteredMinor, out.DriftMinor = -out.ExpectedMinor, -out.EnteredMinor, -out.DriftMinor
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Income
// ---------------------------------------------------------------------------

type incomeRepo struct{ db connection }

const (
	incomeSelect = `SELECT i.id, i.kind, i.source_id, s.name, i.amount_minor, to_char(i.received_on, 'YYYY-MM-DD'),
		i.account_id, a.name, i.holding_id, h.name, i.category_id, c.name, i.note`
	incomeFrom = `FROM fintrack_income i
		LEFT JOIN fintrack_income_sources s ON s.id = i.source_id
		LEFT JOIN fintrack_accounts a ON a.id = i.account_id
		LEFT JOIN fintrack_holdings h ON h.id = i.holding_id
		LEFT JOIN fintrack_categories c ON c.id = i.category_id`
)

func scanIncome(r rowScanner) (Income, error) {
	var i Income
	err := r.Scan(&i.ID, &i.Kind, &i.SourceID, &i.SourceName, &i.AmountMinor, &i.ReceivedOn,
		&i.AccountID, &i.AccountName, &i.HoldingID, &i.HoldingName, &i.CategoryID, &i.CategoryName, &i.Note)
	return i, err
}

func (r incomeRepo) get(ctx context.Context, id int64) (Income, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Income{}, err
	}
	i, err := scanIncome(r.db.QueryRowContext(ctx, incomeSelect+` `+incomeFrom+` WHERE i.id = $1 AND i.user_id = $2`, id, uid))
	return i, mapError(err)
}

func (r incomeRepo) List(ctx context.Context, f ListFilter) ([]Income, int, error) {
	return listPage(ctx, r.db, scanIncome, incomeSelect, incomeFrom,
		`($1::date IS NULL OR i.received_on >= $1::date) AND ($2::date IS NULL OR i.received_on <= $2::date)
		 AND ($3 = '' OR i.kind = $3) AND ($4::bigint IS NULL OR i.account_id = $4::bigint)
		 AND ($5::bigint IS NULL OR i.holding_id = $5::bigint) AND ($6::bigint IS NULL OR i.category_id = $6::bigint)`,
		`i.received_on DESC, i.id DESC`, `i.user_id`, f, f.Kind, f.AccountID, f.HoldingID, f.CategoryID)
}

func (r incomeRepo) Create(ctx context.Context, in IncomeInput) (Income, error) {
	if err := checkSource(ctx, r.db, in.SourceID, in.Kind); err != nil {
		return Income{}, err
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Income{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_income (kind, source_id, amount_minor, received_on, account_id, holding_id, category_id, note, user_id)
		 VALUES ($1, $2, $3, $4::date, $5, $6, $7, $8, $9) RETURNING id`,
		in.Kind, in.SourceID, in.AmountMinor, in.ReceivedOn, in.AccountID, in.HoldingID, in.CategoryID, in.Note, uid).Scan(&id)
	if err != nil {
		return Income{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r incomeRepo) Replace(ctx context.Context, id int64, in IncomeInput) (Income, error) {
	if err := checkSource(ctx, r.db, in.SourceID, in.Kind); err != nil {
		return Income{}, err
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Income{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_income SET kind = $2, source_id = $3, amount_minor = $4, received_on = $5::date,
		        account_id = $6, holding_id = $7, category_id = $8, note = $9
		 WHERE id = $1 AND user_id = $10`,
		id, in.Kind, in.SourceID, in.AmountMinor, in.ReceivedOn, in.AccountID, in.HoldingID, in.CategoryID, in.Note, uid)
	if err != nil {
		return Income{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Income{}, ErrNotFound
	}
	return r.get(ctx, id)
}

func (r incomeRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_income", id)
}

// ---------------------------------------------------------------------------
// Expenses
// ---------------------------------------------------------------------------

type expenseRepo struct{ db connection }

const (
	expenseSelect = `SELECT e.id, e.category_id, c.name, c.color, e.account_id, a.name, e.amount_minor,
		to_char(e.spent_on, 'YYYY-MM-DD'), e.note`
	expenseFrom = `FROM fintrack_expenses e
		LEFT JOIN fintrack_categories c ON c.id = e.category_id
		LEFT JOIN fintrack_accounts a ON a.id = e.account_id`
)

func scanExpense(r rowScanner) (Expense, error) {
	var e Expense
	err := r.Scan(&e.ID, &e.CategoryID, &e.CategoryName, &e.CategoryColor, &e.AccountID, &e.AccountName,
		&e.AmountMinor, &e.SpentOn, &e.Note)
	return e, err
}

func (r expenseRepo) get(ctx context.Context, id int64) (Expense, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Expense{}, err
	}
	e, err := scanExpense(r.db.QueryRowContext(ctx, expenseSelect+` `+expenseFrom+` WHERE e.id = $1 AND e.user_id = $2`, id, uid))
	return e, mapError(err)
}

func (r expenseRepo) List(ctx context.Context, f ListFilter) ([]Expense, int, error) {
	return listPage(ctx, r.db, scanExpense, expenseSelect, expenseFrom,
		`($1::date IS NULL OR e.spent_on >= $1::date) AND ($2::date IS NULL OR e.spent_on <= $2::date)
		 AND ($3::bigint IS NULL OR e.category_id = $3::bigint) AND ($4::bigint IS NULL OR e.account_id = $4::bigint)`,
		`e.spent_on DESC, e.id DESC`, `e.user_id`, f, f.CategoryID, f.AccountID)
}

func (r expenseRepo) Create(ctx context.Context, in ExpenseInput) (Expense, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Expense{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_expenses (category_id, account_id, amount_minor, spent_on, note, user_id)
		 VALUES ($1, $2, $3, $4::date, $5, $6) RETURNING id`,
		in.CategoryID, in.AccountID, in.AmountMinor, in.SpentOn, in.Note, uid).Scan(&id)
	if err != nil {
		return Expense{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r expenseRepo) Replace(ctx context.Context, id int64, in ExpenseInput) (Expense, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Expense{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_expenses SET category_id = $2, account_id = $3, amount_minor = $4, spent_on = $5::date, note = $6
		 WHERE id = $1 AND user_id = $7`,
		id, in.CategoryID, in.AccountID, in.AmountMinor, in.SpentOn, in.Note, uid)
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
// Holdings
// ---------------------------------------------------------------------------

type holdingRepo struct{ db connection }

// holdingSelect adds the lifetime buys, sells and returns of each holding, and
// the value and gain worked out from them (see Holding).
const holdingSelect = `SELECT h.id, h.name, h.type, h.current_value_minor, to_char(h.value_updated_on, 'YYYY-MM-DD'),
	h.interest_rate_bp, to_char(h.maturity_date, 'YYYY-MM-DD'), h.note,
	t.bought, t.sold, r.ret,
	COALESCE(h.current_value_minor, GREATEST(t.bought - t.sold, 0)),
	COALESCE(h.current_value_minor, GREATEST(t.bought - t.sold, 0)) + t.sold + r.ret - t.bought
	FROM fintrack_holdings h
	CROSS JOIN LATERAL (
		SELECT COALESCE(sum(amount_minor) FILTER (WHERE kind = 'buy'), 0)::bigint  AS bought,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'sell'), 0)::bigint AS sold
		  FROM fintrack_investments WHERE holding_id = h.id) t
	CROSS JOIN LATERAL (
		SELECT COALESCE(sum(amount_minor), 0)::bigint AS ret
		  FROM fintrack_income WHERE kind = 'return' AND holding_id = h.id) r`

func scanHolding(r rowScanner) (Holding, error) {
	var h Holding
	err := r.Scan(&h.ID, &h.Name, &h.Type, &h.CurrentValueMinor, &h.ValueUpdatedOn, &h.InterestRateBP, &h.MaturityDate, &h.Note,
		&h.BoughtMinor, &h.SoldMinor, &h.ReturnsMinor, &h.ValueMinor, &h.GainMinor)
	return h, err
}

func (r holdingRepo) get(ctx context.Context, id int64) (Holding, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Holding{}, err
	}
	h, err := scanHolding(r.db.QueryRowContext(ctx, holdingSelect+` WHERE h.id = $1 AND h.user_id = $2`, id, uid))
	return h, mapError(err)
}

func (r holdingRepo) List(ctx context.Context, f ListFilter) ([]Holding, int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM fintrack_holdings WHERE ($1 = '' OR type = $1) AND user_id = $2`, f.Type, uid).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := collect(ctx, r.db, scanHolding,
		holdingSelect+` WHERE ($1 = '' OR h.type = $1) AND h.user_id = $4 ORDER BY lower(h.name), h.id LIMIT $2 OFFSET $3`, f.Type, f.Limit, f.Offset, uid)
	return items, total, err
}

func (r holdingRepo) Create(ctx context.Context, in HoldingInput) (Holding, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Holding{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_holdings (name, type, current_value_minor, value_updated_on, interest_rate_bp, maturity_date, note, user_id)
		 VALUES ($1, $2, $3::bigint, CASE WHEN $3::bigint IS NOT NULL THEN CURRENT_DATE END, $4, $5::date, $6, $7) RETURNING id`,
		in.Name, in.Type, in.CurrentValueMinor, in.InterestRateBP, in.MaturityDate, in.Note, uid).Scan(&id)
	if err != nil {
		return Holding{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r holdingRepo) Replace(ctx context.Context, id int64, in HoldingInput) (Holding, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Holding{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_holdings SET name = $2, type = $3,
		        value_updated_on = CASE WHEN $4::bigint IS NULL THEN NULL
		                                WHEN current_value_minor IS DISTINCT FROM $4::bigint THEN CURRENT_DATE
		                                ELSE value_updated_on END,
		        current_value_minor = $4::bigint, interest_rate_bp = $5, maturity_date = $6::date, note = $7
		 WHERE id = $1 AND user_id = $8`,
		id, in.Name, in.Type, in.CurrentValueMinor, in.InterestRateBP, in.MaturityDate, in.Note, uid)
	if err != nil {
		return Holding{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Holding{}, ErrNotFound
	}
	return r.get(ctx, id)
}

// Delete refuses a holding that still has buys or sells (ErrInUse). Returns
// recorded against it stay as income without a holding.
func (r holdingRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_holdings", id)
}

// ---------------------------------------------------------------------------
// Investment transactions (buys and sells)
// ---------------------------------------------------------------------------

type investmentRepo struct{ db connection }

const (
	investmentSelect = `SELECT t.id, t.holding_id, h.name, h.type, t.kind, t.account_id, a.name, t.amount_minor,
		to_char(t.txn_on, 'YYYY-MM-DD'), t.note`
	investmentFrom = `FROM fintrack_investments t
		JOIN fintrack_holdings h ON h.id = t.holding_id
		LEFT JOIN fintrack_accounts a ON a.id = t.account_id`
)

func scanInvestment(r rowScanner) (Investment, error) {
	var v Investment
	err := r.Scan(&v.ID, &v.HoldingID, &v.HoldingName, &v.HoldingType, &v.Kind, &v.AccountID, &v.AccountName,
		&v.AmountMinor, &v.TxnOn, &v.Note)
	return v, err
}

func (r investmentRepo) get(ctx context.Context, id int64) (Investment, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Investment{}, err
	}
	v, err := scanInvestment(r.db.QueryRowContext(ctx, investmentSelect+` `+investmentFrom+` WHERE t.id = $1 AND t.user_id = $2`, id, uid))
	return v, mapError(err)
}

func (r investmentRepo) List(ctx context.Context, f ListFilter) ([]Investment, int, error) {
	return listPage(ctx, r.db, scanInvestment, investmentSelect, investmentFrom,
		`($1::date IS NULL OR t.txn_on >= $1::date) AND ($2::date IS NULL OR t.txn_on <= $2::date)
		 AND ($3::bigint IS NULL OR t.holding_id = $3::bigint) AND ($4 = '' OR t.kind = $4)
		 AND ($5::bigint IS NULL OR t.account_id = $5::bigint)`,
		`t.txn_on DESC, t.id DESC`, `t.user_id`, f, f.HoldingID, f.Kind, f.AccountID)
}

func (r investmentRepo) Create(ctx context.Context, in InvestmentInput) (Investment, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Investment{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_investments (holding_id, kind, account_id, amount_minor, txn_on, note, user_id)
		 VALUES ($1, $2, $3, $4, $5::date, $6, $7) RETURNING id`,
		in.HoldingID, in.Kind, in.AccountID, in.AmountMinor, in.TxnOn, in.Note, uid).Scan(&id)
	if err != nil {
		return Investment{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r investmentRepo) Replace(ctx context.Context, id int64, in InvestmentInput) (Investment, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Investment{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_investments SET holding_id = $2, kind = $3, account_id = $4, amount_minor = $5, txn_on = $6::date, note = $7
		 WHERE id = $1 AND user_id = $8`,
		id, in.HoldingID, in.Kind, in.AccountID, in.AmountMinor, in.TxnOn, in.Note, uid)
	if err != nil {
		return Investment{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Investment{}, ErrNotFound
	}
	return r.get(ctx, id)
}

func (r investmentRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_investments", id)
}

// ---------------------------------------------------------------------------
// Savings (transfers into a savings account)
// ---------------------------------------------------------------------------

type savingRepo struct{ db connection }

const (
	savingSelect = `SELECT s.id, s.account_id, a.name, s.from_account_id, f.name, s.amount_minor, to_char(s.saved_on, 'YYYY-MM-DD'), s.note`
	savingFrom   = `FROM fintrack_savings s
		LEFT JOIN fintrack_accounts a ON a.id = s.account_id
		LEFT JOIN fintrack_accounts f ON f.id = s.from_account_id`
)

func scanSaving(r rowScanner) (Saving, error) {
	var s Saving
	err := r.Scan(&s.ID, &s.AccountID, &s.AccountName, &s.FromAccountID, &s.FromAccountName, &s.AmountMinor, &s.SavedOn, &s.Note)
	return s, err
}

func (r savingRepo) get(ctx context.Context, id int64) (Saving, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Saving{}, err
	}
	s, err := scanSaving(r.db.QueryRowContext(ctx, savingSelect+` `+savingFrom+` WHERE s.id = $1 AND s.user_id = $2`, id, uid))
	return s, mapError(err)
}

func (r savingRepo) List(ctx context.Context, f ListFilter) ([]Saving, int, error) {
	return listPage(ctx, r.db, scanSaving, savingSelect, savingFrom,
		`($1::date IS NULL OR s.saved_on >= $1::date) AND ($2::date IS NULL OR s.saved_on <= $2::date)
		 AND ($3::bigint IS NULL OR s.account_id = $3::bigint OR s.from_account_id = $3::bigint)`,
		`s.saved_on DESC, s.id DESC`, `s.user_id`, f, f.AccountID)
}

// checkSavingsAccount makes sure the account a saving goes into exists and is
// a savings account: that is what separates saving from other transfers.
func checkSavingsAccount(ctx context.Context, q querier, id *int64) error {
	if id == nil {
		return nil
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return err
	}
	var kind string
	if err := q.QueryRowContext(ctx, `SELECT kind FROM fintrack_accounts WHERE id = $1 AND user_id = $2`, *id, uid).Scan(&kind); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnknownReference
		}
		return err
	}
	if kind != "savings" {
		return invalid("savings go into an account of type Savings account; add one (or change this account's type) on the Accounts page")
	}
	return nil
}

func (r savingRepo) Create(ctx context.Context, in SavingInput) (Saving, error) {
	if err := checkSavingsAccount(ctx, r.db, in.AccountID); err != nil {
		return Saving{}, err
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Saving{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_savings (account_id, from_account_id, amount_minor, saved_on, note, user_id)
		 VALUES ($1, $2, $3, $4::date, $5, $6) RETURNING id`,
		in.AccountID, in.FromAccountID, in.AmountMinor, in.SavedOn, in.Note, uid).Scan(&id)
	if err != nil {
		return Saving{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r savingRepo) Replace(ctx context.Context, id int64, in SavingInput) (Saving, error) {
	if err := checkSavingsAccount(ctx, r.db, in.AccountID); err != nil {
		return Saving{}, err
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Saving{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_savings SET account_id = $2, from_account_id = $3, amount_minor = $4, saved_on = $5::date, note = $6
		 WHERE id = $1 AND user_id = $7`,
		id, in.AccountID, in.FromAccountID, in.AmountMinor, in.SavedOn, in.Note, uid)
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
// Transfers
// ---------------------------------------------------------------------------

type transferRepo struct{ db connection }

const (
	transferSelect = `SELECT t.id, t.from_account_id, f.name, t.to_account_id, a.name, t.amount_minor,
		to_char(t.transferred_on, 'YYYY-MM-DD'), t.note`
	transferFrom = `FROM fintrack_transfers t
		JOIN fintrack_accounts f ON f.id = t.from_account_id
		JOIN fintrack_accounts a ON a.id = t.to_account_id`
)

func scanTransfer(r rowScanner) (Transfer, error) {
	var t Transfer
	err := r.Scan(&t.ID, &t.FromAccountID, &t.FromAccountName, &t.ToAccountID, &t.ToAccountName, &t.AmountMinor, &t.TransferredOn, &t.Note)
	return t, err
}

func (r transferRepo) get(ctx context.Context, id int64) (Transfer, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Transfer{}, err
	}
	t, err := scanTransfer(r.db.QueryRowContext(ctx, transferSelect+` `+transferFrom+` WHERE t.id = $1 AND t.user_id = $2`, id, uid))
	return t, mapError(err)
}

func (r transferRepo) List(ctx context.Context, f ListFilter) ([]Transfer, int, error) {
	return listPage(ctx, r.db, scanTransfer, transferSelect, transferFrom,
		`($1::date IS NULL OR t.transferred_on >= $1::date) AND ($2::date IS NULL OR t.transferred_on <= $2::date)
		 AND ($3::bigint IS NULL OR t.from_account_id = $3::bigint OR t.to_account_id = $3::bigint)`,
		`t.transferred_on DESC, t.id DESC`, `t.user_id`, f, f.AccountID)
}

func (r transferRepo) Create(ctx context.Context, in TransferInput) (Transfer, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Transfer{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_transfers (from_account_id, to_account_id, amount_minor, transferred_on, note, user_id)
		 VALUES ($1, $2, $3, $4::date, $5, $6) RETURNING id`,
		in.FromAccountID, in.ToAccountID, in.AmountMinor, in.TransferredOn, in.Note, uid).Scan(&id)
	if err != nil {
		return Transfer{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r transferRepo) Replace(ctx context.Context, id int64, in TransferInput) (Transfer, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Transfer{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_transfers SET from_account_id = $2, to_account_id = $3, amount_minor = $4, transferred_on = $5::date, note = $6
		 WHERE id = $1 AND user_id = $7`,
		id, in.FromAccountID, in.ToAccountID, in.AmountMinor, in.TransferredOn, in.Note, uid)
	if err != nil {
		return Transfer{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Transfer{}, ErrNotFound
	}
	return r.get(ctx, id)
}

func (r transferRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_transfers", id)
}

// ---------------------------------------------------------------------------
// Budgets
// ---------------------------------------------------------------------------

type budgetRepo struct{ db connection }

const budgetSelect = `SELECT b.id, b.category_id, c.name, c.color, b.amount_minor
	FROM fintrack_budgets b JOIN fintrack_categories c ON c.id = b.category_id`

func scanBudget(r rowScanner) (Budget, error) {
	var b Budget
	err := r.Scan(&b.ID, &b.CategoryID, &b.CategoryName, &b.CategoryColor, &b.AmountMinor)
	return b, err
}

func (r budgetRepo) get(ctx context.Context, id int64) (Budget, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Budget{}, err
	}
	b, err := scanBudget(r.db.QueryRowContext(ctx, budgetSelect+` WHERE b.id = $1 AND b.user_id = $2`, id, uid))
	return b, mapError(err)
}

func (r budgetRepo) List(ctx context.Context, f ListFilter) ([]Budget, int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM fintrack_budgets WHERE ($1::bigint IS NULL OR category_id=$1) AND user_id = $2`, f.CategoryID, uid).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := collect(ctx, r.db, scanBudget,
		budgetSelect+` WHERE ($3::bigint IS NULL OR b.category_id=$3) AND b.user_id = $4 ORDER BY lower(c.name), b.id LIMIT $1 OFFSET $2`, f.Limit, f.Offset, f.CategoryID, uid)
	return items, total, err
}

func (r budgetRepo) Create(ctx context.Context, in BudgetInput) (Budget, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Budget{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_budgets (category_id, amount_minor, user_id) VALUES ($1, $2, $3) RETURNING id`,
		in.CategoryID, in.AmountMinor, uid).Scan(&id)
	if err != nil {
		return Budget{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r budgetRepo) Replace(ctx context.Context, id int64, in BudgetInput) (Budget, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Budget{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_budgets SET category_id = $2, amount_minor = $3 WHERE id = $1 AND user_id = $4`, id, in.CategoryID, in.AmountMinor, uid)
	if err != nil {
		return Budget{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Budget{}, ErrNotFound
	}
	return r.get(ctx, id)
}

func (r budgetRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_budgets", id)
}

// ---------------------------------------------------------------------------
// Recurring rules
// ---------------------------------------------------------------------------

type recurringRepo struct{ db connection }

const (
	recurringSelect = `SELECT r.id, r.name, r.kind, r.amount_minor, r.frequency, to_char(r.next_due_on, 'YYYY-MM-DD'), r.active,
		r.account_id, a.name, r.category_id, c.name, r.source_id, s.name, r.holding_id, h.name`
	recurringFrom = `FROM fintrack_recurring r
		LEFT JOIN fintrack_accounts a ON a.id = r.account_id
		LEFT JOIN fintrack_categories c ON c.id = r.category_id
		LEFT JOIN fintrack_income_sources s ON s.id = r.source_id
		LEFT JOIN fintrack_holdings h ON h.id = r.holding_id`
)

func scanRecurring(r rowScanner) (Recurring, error) {
	var x Recurring
	err := r.Scan(&x.ID, &x.Name, &x.Kind, &x.AmountMinor, &x.Frequency, &x.NextDueOn, &x.Active,
		&x.AccountID, &x.AccountName, &x.CategoryID, &x.CategoryName, &x.SourceID, &x.SourceName, &x.HoldingID, &x.HoldingName)
	return x, err
}

func (r recurringRepo) get(ctx context.Context, id int64) (Recurring, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Recurring{}, err
	}
	x, err := scanRecurring(r.db.QueryRowContext(ctx, recurringSelect+` `+recurringFrom+` WHERE r.id = $1 AND r.user_id = $2`, id, uid))
	return x, mapError(err)
}

func (r recurringRepo) List(ctx context.Context, f ListFilter) ([]Recurring, int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM fintrack_recurring WHERE ($1 = '' OR kind = $1) AND user_id = $2`, f.Kind, uid).Scan(&total); err != nil {
		return nil, 0, err
	}
	items, err := collect(ctx, r.db, scanRecurring,
		recurringSelect+` `+recurringFrom+` WHERE ($1 = '' OR r.kind = $1) AND r.user_id = $4
		 ORDER BY r.active DESC, r.next_due_on, r.id LIMIT $2 OFFSET $3`, f.Kind, f.Limit, f.Offset, uid)
	return items, total, err
}

func anchorDay(nextDue string) (int, error) {
	t, err := time.Parse(dateLayout, nextDue)
	return t.Day(), err
}

func (r recurringRepo) Create(ctx context.Context, in RecurringInput) (Recurring, error) {
	day, err := anchorDay(in.NextDueOn)
	if err != nil {
		return Recurring{}, err
	}
	if err := checkRuleSource(ctx, r.db, in); err != nil {
		return Recurring{}, err
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Recurring{}, err
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_recurring (name, kind, amount_minor, frequency, next_due_on, anchor_day, active,
		                                 account_id, category_id, source_id, holding_id, user_id)
		 VALUES ($1, $2, $3, $4, $5::date, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
		in.Name, in.Kind, in.AmountMinor, in.Frequency, in.NextDueOn, day, in.Active,
		in.AccountID, in.CategoryID, in.SourceID, in.HoldingID, uid).Scan(&id)
	if err != nil {
		return Recurring{}, mapError(err)
	}
	return r.get(ctx, id)
}

func (r recurringRepo) Replace(ctx context.Context, id int64, in RecurringInput) (Recurring, error) {
	day, err := anchorDay(in.NextDueOn)
	if err != nil {
		return Recurring{}, err
	}
	if err := checkRuleSource(ctx, r.db, in); err != nil {
		return Recurring{}, err
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Recurring{}, err
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE fintrack_recurring SET name = $2, kind = $3, amount_minor = $4, frequency = $5, next_due_on = $6::date,
		        anchor_day = CASE WHEN next_due_on = $6::date AND frequency = $5 THEN anchor_day ELSE $7 END, active = $8, account_id = $9, category_id = $10, source_id = $11, holding_id = $12
		 WHERE id = $1 AND user_id = $13`,
		id, in.Name, in.Kind, in.AmountMinor, in.Frequency, in.NextDueOn, day, in.Active,
		in.AccountID, in.CategoryID, in.SourceID, in.HoldingID, uid)
	if err != nil {
		return Recurring{}, mapError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return Recurring{}, ErrNotFound
	}
	return r.get(ctx, id)
}

func (r recurringRepo) Delete(ctx context.Context, id int64) error {
	return deleteByID(ctx, r.db, "fintrack_recurring", id)
}

// checkRuleSource makes sure a recurring income rule uses an income source (any kind).
func checkRuleSource(ctx context.Context, q querier, in RecurringInput) error {
	if in.Kind != "income" || in.SourceID == nil {
		return nil
	}
	uid, err := userctx.ID(ctx)
	if err != nil {
		return err
	}
	var one int
	if err := q.QueryRowContext(ctx, `SELECT 1 FROM fintrack_income_sources WHERE id = $1 AND user_id = $2`, *in.SourceID, uid).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnknownReference
		}
		return err
	}
	return nil
}

func (r categoryRepo) Get(ctx context.Context, id int64) (Category, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Category{}, err
	}
	v, err := scanCategory(r.db.QueryRowContext(ctx, categorySelect+` FROM fintrack_categories WHERE id=$1 AND user_id=$2`, id, uid))
	return v, mapError(err)
}

func (r sourceRepo) Get(ctx context.Context, id int64) (IncomeSource, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return IncomeSource{}, err
	}
	v, err := scanSource(r.db.QueryRowContext(ctx, `SELECT `+sourceColumns+` FROM fintrack_income_sources WHERE id=$1 AND user_id=$2`, id, uid))
	return v, mapError(err)
}

func (r accountRepo) Get(ctx context.Context, id int64) (Account, error) {
	return r.get(ctx, r.db, id)
}

func (r incomeRepo) Get(ctx context.Context, id int64) (Income, error) {
	return r.get(ctx, id)
}

func (r expenseRepo) Get(ctx context.Context, id int64) (Expense, error) {
	return r.get(ctx, id)
}

func (r holdingRepo) Get(ctx context.Context, id int64) (Holding, error) {
	return r.get(ctx, id)
}

func (r investmentRepo) Get(ctx context.Context, id int64) (Investment, error) {
	return r.get(ctx, id)
}

func (r savingRepo) Get(ctx context.Context, id int64) (Saving, error) {
	return r.get(ctx, id)
}

func (r transferRepo) Get(ctx context.Context, id int64) (Transfer, error) {
	return r.get(ctx, id)
}

func (r budgetRepo) Get(ctx context.Context, id int64) (Budget, error) {
	return r.get(ctx, id)
}

func (r recurringRepo) Get(ctx context.Context, id int64) (Recurring, error) {
	return r.get(ctx, id)
}
func (r budgetRepo) Set(ctx context.Context, in BudgetInput) (Budget, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Budget{}, err
	}
	var id int64
	// The WHERE keeps an existing budget of someone else's category untouched.
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO fintrack_budgets (category_id, amount_minor, user_id) VALUES ($1, $2, $3)
		 ON CONFLICT (category_id) DO UPDATE SET amount_minor = EXCLUDED.amount_minor
		 WHERE fintrack_budgets.user_id = EXCLUDED.user_id RETURNING id`,
		in.CategoryID, in.AmountMinor, uid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Budget{}, ErrUnknownReference
	}
	if err != nil {
		return Budget{}, mapError(err)
	}
	return r.get(ctx, id)
}
