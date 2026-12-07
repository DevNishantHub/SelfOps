-- FinTrack: make money connect across tables.
--
--  * Accounts get an opening balance; the shown balance is computed from every
--    entry linked to the account (income, expenses, buys/sells, savings,
--    transfers). Credit cards and loans are accounts too (balance below zero =
--    money owed), so debt and overdraft can be recorded.
--  * Transfers move money between accounts (ATM, wallet top-up, card payment,
--    loan received or repaid) without faking an expense plus income.
--  * Income gets a managed list of sources, and kinds 'return' (interest,
--    dividends, rent: linked to a holding) and 'refund' (reduces spending).
--  * Investments become holdings with many buy/sell transactions, a current
--    value kept in one place, and optional rate and maturity date.
--  * Savings are transfers into a savings account.
--  * Budgets per category and recurring rules (rent, SIP, salary...).
--
-- Existing data is converted in place. Money is still whole paise in BIGINT.

-- ---------------------------------------------------------------------------
-- Accounts
-- ---------------------------------------------------------------------------
ALTER TABLE fintrack_accounts DROP CONSTRAINT IF EXISTS fintrack_accounts_kind_check;
ALTER TABLE fintrack_accounts DROP CONSTRAINT IF EXISTS fintrack_accounts_balance_minor_check;
ALTER TABLE fintrack_accounts RENAME COLUMN balance_minor TO opening_balance_minor;
ALTER TABLE fintrack_accounts ADD CONSTRAINT fintrack_accounts_kind_check
    CHECK (kind IN ('bank', 'savings', 'cash', 'wallet', 'credit_card', 'loan', 'other'));
ALTER TABLE fintrack_accounts ADD CONSTRAINT fintrack_accounts_opening_check
    CHECK (opening_balance_minor BETWEEN -10000000000000 AND 10000000000000);

-- Old savings entries pointing at an account used to be shown beside a balance
-- typed by hand. They now move the balance, so take them out of the opening
-- balance: every account shows exactly the balance it had before this change.
UPDATE fintrack_accounts a
   SET opening_balance_minor = a.opening_balance_minor
       - COALESCE((SELECT sum(s.amount_minor) FROM fintrack_savings s WHERE s.account_id = a.id), 0);

-- Each time the owner compares an account with the real bank balance.
CREATE TABLE fintrack_account_checks (
    id            BIGSERIAL PRIMARY KEY,
    account_id    BIGINT      NOT NULL REFERENCES fintrack_accounts (id) ON DELETE CASCADE,
    checked_on    DATE        NOT NULL,
    expected_minor BIGINT     NOT NULL,
    entered_minor BIGINT      NOT NULL,
    drift_minor   BIGINT      NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fintrack_account_checks_account_idx ON fintrack_account_checks (account_id, id);

-- ---------------------------------------------------------------------------
-- Income sources (a managed list instead of free text)
-- ---------------------------------------------------------------------------
CREATE TABLE fintrack_income_sources (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    kind       TEXT        NOT NULL CHECK (kind IN ('earned', 'other')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX fintrack_income_sources_name_key ON fintrack_income_sources (lower(name));

-- Refunds, reimbursements and cashback reduce the expense they came from.
ALTER TABLE fintrack_income DROP CONSTRAINT IF EXISTS fintrack_income_kind_check;
ALTER TABLE fintrack_income ADD CONSTRAINT fintrack_income_kind_check
    CHECK (kind IN ('earned', 'other', 'return', 'refund'));
UPDATE fintrack_income SET kind = 'refund'
 WHERE kind = 'other' AND lower(btrim(source)) IN ('refund', 'reimbursement', 'cashback');

-- One source per distinct name (ignoring case and spaces): "Salary", "salary"
-- and " Salary " become one.
INSERT INTO fintrack_income_sources (name, kind)
SELECT name, kind FROM (
    SELECT DISTINCT ON (lower(btrim(source))) left(btrim(source), 50) AS name, kind
      FROM fintrack_income
     WHERE kind IN ('earned', 'other') AND btrim(source) <> ''
     ORDER BY lower(btrim(source)), received_on DESC, id DESC
) s
ON CONFLICT (lower(name)) DO NOTHING;

INSERT INTO fintrack_income_sources (name, kind) VALUES
    ('Salary', 'earned'), ('Freelance', 'earned'), ('Business', 'earned'),
    ('Gift', 'other'), ('Other', 'other')
ON CONFLICT (lower(name)) DO NOTHING;

-- ---------------------------------------------------------------------------
-- Investments -> holdings + transactions
-- ---------------------------------------------------------------------------
CREATE TABLE fintrack_holdings (
    id                  BIGSERIAL PRIMARY KEY,
    name                TEXT   NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    type                TEXT   NOT NULL CHECK (type IN
        ('stocks', 'mutual_fund', 'fixed_deposit', 'gold', 'crypto', 'real_estate', 'retirement', 'other')),
    current_value_minor BIGINT CHECK (current_value_minor BETWEEN 0 AND 10000000000000),
    value_updated_on    DATE,
    interest_rate_bp    INTEGER CHECK (interest_rate_bp BETWEEN 0 AND 10000),
    maturity_date       DATE,
    note                TEXT   NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX fintrack_holdings_name_key ON fintrack_holdings (lower(name));

-- Old rows with the same name become one holding. Its value is the sum of the
-- values that were entered (an amount with no value counts as its cost).
WITH g AS (
    SELECT lower(btrim(name)) AS k,
           (array_agg(left(btrim(name), 100) ORDER BY invested_on DESC, id DESC))[1] AS name,
           (array_agg(type ORDER BY invested_on DESC, id DESC))[1] AS type,
           bool_or(current_value_minor IS NOT NULL) AS has_value,
           sum(COALESCE(current_value_minor, amount_minor)) AS value
      FROM fintrack_investments
     GROUP BY 1
)
INSERT INTO fintrack_holdings (name, type, current_value_minor, value_updated_on)
SELECT name, type,
       CASE WHEN has_value THEN least(value, 10000000000000) END,
       CASE WHEN has_value THEN CURRENT_DATE END
  FROM g;

ALTER TABLE fintrack_investments ADD COLUMN holding_id BIGINT REFERENCES fintrack_holdings (id) ON DELETE RESTRICT;
UPDATE fintrack_investments i SET holding_id = h.id
  FROM fintrack_holdings h WHERE lower(h.name) = lower(left(btrim(i.name), 100));
ALTER TABLE fintrack_investments ALTER COLUMN holding_id SET NOT NULL;
ALTER TABLE fintrack_investments DROP COLUMN name;
ALTER TABLE fintrack_investments DROP COLUMN type;
ALTER TABLE fintrack_investments DROP COLUMN current_value_minor;
ALTER TABLE fintrack_investments RENAME COLUMN invested_on TO txn_on;
ALTER TABLE fintrack_investments ADD COLUMN kind TEXT NOT NULL DEFAULT 'buy' CHECK (kind IN ('buy', 'sell'));
ALTER TABLE fintrack_investments ADD COLUMN account_id BIGINT REFERENCES fintrack_accounts (id) ON DELETE SET NULL;
ALTER INDEX fintrack_investments_date_idx RENAME TO fintrack_investments_txn_date_idx;
CREATE INDEX fintrack_investments_holding_idx ON fintrack_investments (holding_id);
CREATE INDEX fintrack_investments_account_idx ON fintrack_investments (account_id);

-- ---------------------------------------------------------------------------
-- Income: managed source, account, holding (returns) and category (refunds)
-- ---------------------------------------------------------------------------
ALTER TABLE fintrack_income ADD COLUMN source_id  BIGINT REFERENCES fintrack_income_sources (id) ON DELETE RESTRICT;
ALTER TABLE fintrack_income ADD COLUMN account_id BIGINT REFERENCES fintrack_accounts (id) ON DELETE SET NULL;
ALTER TABLE fintrack_income ADD COLUMN holding_id BIGINT REFERENCES fintrack_holdings (id) ON DELETE SET NULL;
ALTER TABLE fintrack_income ADD COLUMN category_id BIGINT REFERENCES fintrack_categories (id) ON DELETE SET NULL;
UPDATE fintrack_income i SET source_id = s.id
  FROM fintrack_income_sources s
 WHERE i.kind IN ('earned', 'other') AND lower(s.name) = lower(left(btrim(i.source), 50));
ALTER TABLE fintrack_income DROP COLUMN source;
CREATE INDEX fintrack_income_account_idx ON fintrack_income (account_id);
CREATE INDEX fintrack_income_holding_idx ON fintrack_income (holding_id);

-- ---------------------------------------------------------------------------
-- Expenses and savings get accounts
-- ---------------------------------------------------------------------------
ALTER TABLE fintrack_expenses ADD COLUMN account_id BIGINT REFERENCES fintrack_accounts (id) ON DELETE SET NULL;
CREATE INDEX fintrack_expenses_account_idx ON fintrack_expenses (account_id);

-- A saving moves money from one account (optional) into a savings account.
ALTER TABLE fintrack_savings ADD COLUMN from_account_id BIGINT REFERENCES fintrack_accounts (id) ON DELETE SET NULL;
CREATE INDEX fintrack_savings_from_idx ON fintrack_savings (from_account_id);

-- ---------------------------------------------------------------------------
-- Transfers between accounts
-- ---------------------------------------------------------------------------
CREATE TABLE fintrack_transfers (
    id              BIGSERIAL PRIMARY KEY,
    from_account_id BIGINT NOT NULL REFERENCES fintrack_accounts (id) ON DELETE RESTRICT,
    to_account_id   BIGINT NOT NULL REFERENCES fintrack_accounts (id) ON DELETE RESTRICT,
    amount_minor    BIGINT NOT NULL CHECK (amount_minor BETWEEN 1 AND 10000000000000),
    transferred_on  DATE   NOT NULL,
    note            TEXT   NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (from_account_id <> to_account_id)
);
CREATE INDEX fintrack_transfers_date_idx ON fintrack_transfers (transferred_on);
CREATE INDEX fintrack_transfers_from_idx ON fintrack_transfers (from_account_id);
CREATE INDEX fintrack_transfers_to_idx   ON fintrack_transfers (to_account_id);

-- ---------------------------------------------------------------------------
-- Budgets and recurring rules
-- ---------------------------------------------------------------------------
CREATE TABLE fintrack_budgets (
    id           BIGSERIAL PRIMARY KEY,
    category_id  BIGINT NOT NULL UNIQUE REFERENCES fintrack_categories (id) ON DELETE CASCADE,
    amount_minor BIGINT NOT NULL CHECK (amount_minor BETWEEN 1 AND 10000000000000),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE fintrack_recurring (
    id           BIGSERIAL PRIMARY KEY,
    name         TEXT   NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    kind         TEXT   NOT NULL CHECK (kind IN ('expense', 'income', 'investment')),
    amount_minor BIGINT NOT NULL CHECK (amount_minor BETWEEN 1 AND 10000000000000),
    frequency    TEXT   NOT NULL CHECK (frequency IN ('weekly', 'monthly', 'yearly')),
    next_due_on  DATE   NOT NULL,
    anchor_day   SMALLINT NOT NULL CHECK (anchor_day BETWEEN 1 AND 31),
    active       BOOLEAN NOT NULL DEFAULT true,
    account_id   BIGINT REFERENCES fintrack_accounts (id) ON DELETE SET NULL,
    category_id  BIGINT REFERENCES fintrack_categories (id) ON DELETE CASCADE,
    source_id    BIGINT REFERENCES fintrack_income_sources (id) ON DELETE CASCADE,
    holding_id   BIGINT REFERENCES fintrack_holdings (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fintrack_recurring_due_idx ON fintrack_recurring (next_due_on) WHERE active;
