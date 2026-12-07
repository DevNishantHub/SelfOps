-- FinTrack schema: categories, income, expenses, investments, savings and bank accounts.
--
-- Money is stored as whole minor units (paise for INR) in BIGINT columns, so
-- sums are exact. Dates are plain DATE values (the day the money moved), which
-- keeps "today", "this week" and "this month" free of time zone surprises.

-- Expense categories chosen by the owner (e.g. "Food", "Rent"). Names are unique ignoring case.
CREATE TABLE fintrack_categories (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    color      TEXT        CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX fintrack_categories_name_key ON fintrack_categories (lower(name));

-- Bank accounts, cash and wallets, each with a balance the owner keeps up to date.
CREATE TABLE fintrack_accounts (
    id            BIGSERIAL PRIMARY KEY,
    name          TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    kind          TEXT        NOT NULL CHECK (kind IN ('bank', 'cash', 'wallet', 'other')),
    balance_minor BIGINT      NOT NULL CHECK (balance_minor BETWEEN 0 AND 10000000000000),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX fintrack_accounts_name_key ON fintrack_accounts (lower(name));

-- Money received. kind 'earned' is regular income (salary, freelance...);
-- kind 'other' is money in that is not earnings (gifts, refunds, cashback...).
CREATE TABLE fintrack_income (
    id           BIGSERIAL PRIMARY KEY,
    kind         TEXT   NOT NULL CHECK (kind IN ('earned', 'other')),
    source       TEXT   NOT NULL CHECK (char_length(source) BETWEEN 1 AND 100),
    amount_minor BIGINT NOT NULL CHECK (amount_minor BETWEEN 1 AND 10000000000000),
    received_on  DATE   NOT NULL,
    note         TEXT   NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fintrack_income_date_idx ON fintrack_income (received_on);

-- Money spent. Deleting a category keeps its expenses, with no category.
CREATE TABLE fintrack_expenses (
    id           BIGSERIAL PRIMARY KEY,
    category_id  BIGINT REFERENCES fintrack_categories (id) ON DELETE SET NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor BETWEEN 1 AND 10000000000000),
    spent_on     DATE   NOT NULL,
    note         TEXT   NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fintrack_expenses_date_idx     ON fintrack_expenses (spent_on);
CREATE INDEX fintrack_expenses_category_idx ON fintrack_expenses (category_id);

-- Money put into investments. current_value_minor is optional: the owner's
-- latest estimate of what the holding is worth now.
CREATE TABLE fintrack_investments (
    id                  BIGSERIAL PRIMARY KEY,
    name                TEXT   NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    type                TEXT   NOT NULL CHECK (type IN
        ('stocks', 'mutual_fund', 'fixed_deposit', 'gold', 'crypto', 'real_estate', 'retirement', 'other')),
    amount_minor        BIGINT NOT NULL CHECK (amount_minor BETWEEN 1 AND 10000000000000),
    current_value_minor BIGINT CHECK (current_value_minor BETWEEN 0 AND 10000000000000),
    invested_on         DATE   NOT NULL,
    note                TEXT   NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fintrack_investments_date_idx ON fintrack_investments (invested_on);

-- Money set aside as savings. Deleting an account keeps its savings entries.
CREATE TABLE fintrack_savings (
    id           BIGSERIAL PRIMARY KEY,
    account_id   BIGINT REFERENCES fintrack_accounts (id) ON DELETE SET NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor BETWEEN 1 AND 10000000000000),
    saved_on     DATE   NOT NULL,
    note         TEXT   NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fintrack_savings_date_idx    ON fintrack_savings (saved_on);
CREATE INDEX fintrack_savings_account_idx ON fintrack_savings (account_id);
