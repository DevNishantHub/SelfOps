package fintrack

import (
	"context"
	"database/sql"
	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/userctx"
)

// dateRange is the SQL condition "column is inside the optional from/to
// period" using $1 and $2.
func dateRange(col string) string {
	return `($1::date IS NULL OR ` + col + ` >= $1::date) AND ($2::date IS NULL OR ` + col + ` <= $2::date)`
}

// Summary totals the period in one read-only transaction, so the numbers on
// the dashboard all describe the same moment.
func (s *PostgresStore) Summary(ctx context.Context, q SummaryQuery) (Summary, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return Summary{}, err
	}
	today, err := time.Parse(dateLayout, q.Today)
	if err != nil {
		today = time.Now()
	}
	out := Summary{From: q.From, To: q.To, Today: today.Format(dateLayout),
		ExpenseByCategory: []CategoryTotal{}, Accounts: []Account{}, Budgets: []BudgetStatus{}, Trend: []MonthPoint{}}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback() // read-only: nothing to commit

	from, to := nullDate(q.From), nullDate(q.To)

	// Money in, split by kind. Refunds are not income: they reduce spending.
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(sum(amount_minor) FILTER (WHERE kind = 'earned'), 0)::bigint,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'other'), 0)::bigint,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'return'), 0)::bigint,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'refund'), 0)::bigint
		FROM fintrack_income WHERE `+dateRange("received_on")+` AND user_id = $3`,
		from, to, uid).Scan(&out.IncomeEarnedMinor, &out.IncomeOtherMinor, &out.IncomeReturnMinor, &out.RefundMinor); err != nil {
		return out, err
	}

	// Money out: spending, buys and sells, savings.
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(sum(amount_minor), 0)::bigint FROM fintrack_expenses WHERE `+dateRange("spent_on")+` AND user_id = $3`,
		from, to, uid).Scan(&out.ExpenseGrossMinor); err != nil {
		return out, err
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(sum(amount_minor) FILTER (WHERE kind = 'buy'), 0)::bigint,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'sell'), 0)::bigint
		FROM fintrack_investments WHERE `+dateRange("txn_on")+` AND user_id = $3`,
		from, to, uid).Scan(&out.InvestmentBuyMinor, &out.InvestmentSellMinor); err != nil {
		return out, err
	}
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(sum(amount_minor), 0)::bigint FROM fintrack_savings WHERE `+dateRange("saved_on")+` AND user_id = $3`,
		from, to, uid).Scan(&out.SavingMinor); err != nil {
		return out, err
	}
	out.Finish()

	// Average monthly spend over completed months (after refunds), independent of the period.
	thisMonth := MonthStart(today)
	var firstExpense sql.NullString
	var completed, current int64
	if err := tx.QueryRowContext(ctx, `
		SELECT (SELECT to_char(min(spent_on), 'YYYY-MM-DD') FROM fintrack_expenses WHERE user_id = $4),
		       COALESCE(sum(amt) FILTER (WHERE d >= $1::date AND d < $2::date), 0)::bigint,
		       COALESCE(sum(amt) FILTER (WHERE d >= $2::date AND d <= $3::date), 0)::bigint
		FROM (SELECT spent_on AS d, amount_minor AS amt FROM fintrack_expenses WHERE user_id = $4
		      UNION ALL
		      SELECT received_on, -amount_minor FROM fintrack_income WHERE kind = 'refund' AND user_id = $4) x`,
		AverageWindowStart(today).Format(dateLayout), thisMonth.Format(dateLayout), today.Format(dateLayout), uid,
	).Scan(&firstExpense, &completed, &current); err != nil {
		return out, err
	}
	if firstExpense.Valid {
		if first, err := time.Parse(dateLayout, firstExpense.String); err == nil {
			out.AvgMonthlyExpenseMinor, out.AvgMonths, out.AvgPartial = AverageMonthly(completed, current, first, today)
		}
	}

	// Holdings: value now, cost, returns and gain over their whole life.
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(sum(COALESCE(h.current_value_minor, GREATEST(t.bought - t.sold, 0))), 0)::bigint,
		       COALESCE(sum(t.bought - t.sold), 0)::bigint,
		       COALESCE(sum(t.sold), 0)::bigint,
		       COALESCE(sum(t.bought), 0)::bigint
		FROM fintrack_holdings h
		CROSS JOIN LATERAL (
			SELECT COALESCE(sum(amount_minor) FILTER (WHERE kind = 'buy'), 0)  AS bought,
			       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'sell'), 0) AS sold
			  FROM fintrack_investments WHERE holding_id = h.id) t
		WHERE h.user_id = $1`, uid,
	).Scan(&out.InvestmentValueMinor, &out.InvestmentCostMinor, new(int64), new(int64)); err != nil {
		return out, err
	}
	var sold, bought int64
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(sum(amount_minor) FILTER (WHERE kind = 'sell'), 0)::bigint,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'buy'), 0)::bigint FROM fintrack_investments WHERE user_id = $1`, uid).Scan(&sold, &bought); err != nil {
		return out, err
	}
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(sum(amount_minor), 0)::bigint FROM fintrack_income WHERE kind = 'return' AND user_id = $1`, uid).Scan(&out.InvestmentReturnsMinor); err != nil {
		return out, err
	}
	out.InvestmentGainMinor = out.InvestmentValueMinor + sold + out.InvestmentReturnsMinor - bought

	// Spending by category for the period (refunds subtract), biggest first.
	if out.ExpenseByCategory, err = collect(ctx, tx, func(r rowScanner) (CategoryTotal, error) {
		var c CategoryTotal
		err := r.Scan(&c.CategoryID, &c.Name, &c.Color, &c.TotalMinor)
		return c, err
	}, `
		SELECT c.id, COALESCE(c.name, 'Uncategorized'), c.color, x.total
		FROM (SELECT category_id, sum(amt)::bigint AS total
		        FROM (SELECT category_id, amount_minor AS amt FROM fintrack_expenses WHERE `+dateRange("spent_on")+` AND user_id = $3
		              UNION ALL
		              SELECT category_id, -amount_minor FROM fintrack_income WHERE kind = 'refund' AND `+dateRange("received_on")+` AND user_id = $3) y
		       GROUP BY category_id HAVING sum(amt) > 0) x
		LEFT JOIN fintrack_categories c ON c.id = x.category_id
		ORDER BY x.total DESC, 2`, from, to, uid); err != nil {
		return out, err
	}

	// Accounts, with balances computed from their linked entries.
	if out.Accounts, err = collect(ctx, tx, scanAccount, accountSelect+` WHERE a.user_id = $1 ORDER BY lower(a.name), a.id`, uid); err != nil {
		return out, err
	}
	out.FinishAccounts()

	// Budgets against this month's spending.
	monthEnd := time.Date(thisMonth.Year(), thisMonth.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	if out.Budgets, err = collect(ctx, tx, func(r rowScanner) (BudgetStatus, error) {
		var b BudgetStatus
		err := r.Scan(&b.CategoryID, &b.Name, &b.Color, &b.BudgetMinor, &b.SpentMinor)
		b.RemainingMinor = b.BudgetMinor - b.SpentMinor
		return b, err
	}, `
		SELECT b.category_id, c.name, c.color, b.amount_minor,
		       COALESCE((SELECT sum(amount_minor) FROM fintrack_expenses e
		                  WHERE e.category_id = b.category_id AND e.user_id = $3 AND e.spent_on BETWEEN $1::date AND $2::date), 0)::bigint
		     - COALESCE((SELECT sum(amount_minor) FROM fintrack_income i
		                  WHERE i.kind = 'refund' AND i.category_id = b.category_id AND i.user_id = $3
		                    AND i.received_on BETWEEN $1::date AND $2::date), 0)::bigint
		FROM fintrack_budgets b JOIN fintrack_categories c ON c.id = b.category_id
		WHERE b.user_id = $3
		ORDER BY lower(c.name)`, thisMonth.Format(dateLayout), monthEnd.Format(dateLayout), uid); err != nil {
		return out, err
	}

	// Month-by-month trend: the last six months, oldest first.
	if out.Trend, err = collect(ctx, tx, func(r rowScanner) (MonthPoint, error) {
		var m MonthPoint
		err := r.Scan(&m.Month, &m.IncomeMinor, &m.ExpenseMinor)
		m.SavingsRateBP = SavingsRate(m.IncomeMinor, m.ExpenseMinor)
		return m, err
	}, `
		SELECT to_char(m, 'YYYY-MM'),
		       COALESCE((SELECT sum(amount_minor) FROM fintrack_income
		                  WHERE kind IN ('earned', 'other', 'return') AND user_id = $2 AND received_on >= m AND received_on < m + interval '1 month'), 0)::bigint,
		       COALESCE((SELECT sum(amount_minor) FROM fintrack_expenses
		                  WHERE user_id = $2 AND spent_on >= m AND spent_on < m + interval '1 month'), 0)::bigint
		     - COALESCE((SELECT sum(amount_minor) FROM fintrack_income
		                  WHERE kind = 'refund' AND user_id = $2 AND received_on >= m AND received_on < m + interval '1 month'), 0)::bigint
		FROM (SELECT ($1::date - make_interval(months => n))::date AS m FROM generate_series(0, 5) n) months
		ORDER BY m`, thisMonth.Format(dateLayout), uid); err != nil {
		return out, err
	}
	return out, nil
}

// RunRecurring implements Store.RunRecurring. Every active rule due on or
// before today creates one entry per missed date (at most a year's worth per
// rule per run), then moves its next due date forward. It all happens in one
// transaction, and a rule is locked while it is processed, so two browser tabs
// running it at once never create an entry twice.
func (s *PostgresStore) RunRecurring(ctx context.Context, today string) (int, error) {
	uid, err := userctx.ID(ctx)
	if err != nil {
		return 0, err
	}
	end, err := time.Parse(dateLayout, today)
	if err != nil {
		return 0, invalid("today must be a date like 2026-03-27")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	type rule struct {
		id, amount            int64
		name, kind, frequency string
		due                   string
		anchor                int
		account, cat, src, hd *int64
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, name, kind, amount_minor, frequency, to_char(next_due_on, 'YYYY-MM-DD'), anchor_day,
		       account_id, category_id, source_id, holding_id
		FROM fintrack_recurring WHERE active AND next_due_on <= $1::date AND user_id = $2 ORDER BY id FOR UPDATE`, today, uid)
	if err != nil {
		return 0, err
	}
	var rules []rule
	for rows.Next() {
		var r rule
		if err := rows.Scan(&r.id, &r.name, &r.kind, &r.amount, &r.frequency, &r.due, &r.anchor, &r.account, &r.cat, &r.src, &r.hd); err != nil {
			rows.Close()
			return 0, err
		}
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	made := 0
	for _, r := range rules {
		due, err := time.Parse(dateLayout, r.due)
		if err != nil {
			return 0, err
		}
		for n := 0; !due.After(end) && n < 366; n++ {
			day := due.Format(dateLayout)
			switch r.kind {
			case "expense":
				_, err = tx.ExecContext(ctx, `INSERT INTO fintrack_expenses (category_id, account_id, amount_minor, spent_on, note, user_id)
					VALUES ($1, $2, $3, $4::date, $5, $6)`, r.cat, r.account, r.amount, day, r.name, uid)
			case "income":
				_, err = tx.ExecContext(ctx, `INSERT INTO fintrack_income (kind, source_id, account_id, amount_minor, received_on, note, user_id)
					SELECT s.kind, s.id, $2, $3, $4::date, $5, $6 FROM fintrack_income_sources s WHERE s.id = $1 AND s.user_id = $6`,
					r.src, r.account, r.amount, day, r.name, uid)
			default: // investment: a buy, such as a monthly SIP
				_, err = tx.ExecContext(ctx, `INSERT INTO fintrack_investments (holding_id, kind, account_id, amount_minor, txn_on, note, user_id)
					VALUES ($1, 'buy', $2, $3, $4::date, $5, $6)`, r.hd, r.account, r.amount, day, r.name, uid)
			}
			if err != nil {
				return 0, mapError(err)
			}
			made++
			due = NextDue(due, r.frequency, r.anchor)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fintrack_recurring SET next_due_on = $2::date WHERE id = $1 AND user_id = $3`,
			r.id, due.Format(dateLayout), uid); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return made, nil
}
