-- Multi-user support.
--
--  * users: the people allowed to sign in (managed on the admin page). The one
--    address in AUTH_ALLOWED_EMAIL is always the admin.
--  * Every data table gets user_id, so each person only ever sees their own
--    records. Existing rows are adopted by the admin when the API starts (the
--    admin's address lives in the environment, not in SQL); user_id is then
--    made NOT NULL.
--  * Every reference between two tables becomes a composite (user_id, id)
--    foreign key, so the database itself refuses a record that points at
--    another person's category, account, holding or source.
--  * Names that were unique are now unique per user.
--
-- Needs PostgreSQL 15+ (ON DELETE SET NULL with a column list).

CREATE TABLE users (
    id          BIGSERIAL PRIMARY KEY,
    email       TEXT        NOT NULL CHECK (email = lower(email) AND char_length(email) BETWEEN 3 AND 254),
    google_sub  TEXT,
    name        TEXT        NOT NULL DEFAULT '' CHECK (char_length(name) <= 80),
    role        TEXT        NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
    active      BOOLEAN     NOT NULL DEFAULT true,
    avatar      BYTEA,
    avatar_type TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login  TIMESTAMPTZ,
    CHECK ((avatar IS NULL) = (avatar_type IS NULL))
);
CREATE UNIQUE INDEX users_email_key ON users (email);
CREATE UNIQUE INDEX users_google_sub_key ON users (google_sub) WHERE google_sub IS NOT NULL;
CREATE UNIQUE INDEX users_single_admin ON users ((true)) WHERE role = 'admin';

-- ---------------------------------------------------------------------------
-- user_id on every data table (nullable until the admin adopts old rows)
-- ---------------------------------------------------------------------------
ALTER TABLE habtrack_categories      ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE habtrack_tasks           ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_categories      ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_accounts        ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_account_checks  ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_income_sources  ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_income          ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_expenses        ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_holdings        ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_investments     ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_savings         ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_transfers       ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_budgets         ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE fintrack_recurring       ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;

CREATE INDEX habtrack_categories_user_idx     ON habtrack_categories (user_id);
CREATE INDEX habtrack_tasks_user_idx          ON habtrack_tasks (user_id);
CREATE INDEX fintrack_categories_user_idx     ON fintrack_categories (user_id);
CREATE INDEX fintrack_accounts_user_idx       ON fintrack_accounts (user_id);
CREATE INDEX fintrack_account_checks_user_idx ON fintrack_account_checks (user_id);
CREATE INDEX fintrack_income_sources_user_idx ON fintrack_income_sources (user_id);
CREATE INDEX fintrack_income_user_idx         ON fintrack_income (user_id);
CREATE INDEX fintrack_expenses_user_idx       ON fintrack_expenses (user_id);
CREATE INDEX fintrack_holdings_user_idx       ON fintrack_holdings (user_id);
CREATE INDEX fintrack_investments_user_idx    ON fintrack_investments (user_id);
CREATE INDEX fintrack_savings_user_idx        ON fintrack_savings (user_id);
CREATE INDEX fintrack_transfers_user_idx      ON fintrack_transfers (user_id);
CREATE INDEX fintrack_budgets_user_idx        ON fintrack_budgets (user_id);
CREATE INDEX fintrack_recurring_user_idx      ON fintrack_recurring (user_id);

-- ---------------------------------------------------------------------------
-- Names are unique per user, not globally
-- ---------------------------------------------------------------------------
DROP INDEX habtrack_categories_name_key;
CREATE UNIQUE INDEX habtrack_categories_name_key ON habtrack_categories (user_id, lower(name));
DROP INDEX fintrack_categories_name_key;
CREATE UNIQUE INDEX fintrack_categories_name_key ON fintrack_categories (user_id, lower(name));
DROP INDEX fintrack_accounts_name_key;
CREATE UNIQUE INDEX fintrack_accounts_name_key ON fintrack_accounts (user_id, lower(name));
DROP INDEX fintrack_income_sources_name_key;
CREATE UNIQUE INDEX fintrack_income_sources_name_key ON fintrack_income_sources (user_id, lower(name));
DROP INDEX fintrack_holdings_name_key;
CREATE UNIQUE INDEX fintrack_holdings_name_key ON fintrack_holdings (user_id, lower(name));

-- ---------------------------------------------------------------------------
-- Composite keys: a reference must stay inside one user's data
-- ---------------------------------------------------------------------------
ALTER TABLE habtrack_categories     ADD CONSTRAINT habtrack_categories_user_id_id_key     UNIQUE (user_id, id);
ALTER TABLE fintrack_categories     ADD CONSTRAINT fintrack_categories_user_id_id_key     UNIQUE (user_id, id);
ALTER TABLE fintrack_accounts       ADD CONSTRAINT fintrack_accounts_user_id_id_key       UNIQUE (user_id, id);
ALTER TABLE fintrack_income_sources ADD CONSTRAINT fintrack_income_sources_user_id_id_key UNIQUE (user_id, id);
ALTER TABLE fintrack_holdings       ADD CONSTRAINT fintrack_holdings_user_id_id_key       UNIQUE (user_id, id);

-- habtrack_tasks -> habtrack_categories
ALTER TABLE habtrack_tasks DROP CONSTRAINT habtrack_tasks_category_id_fkey;
ALTER TABLE habtrack_tasks ADD CONSTRAINT habtrack_tasks_category_fk
    FOREIGN KEY (user_id, category_id) REFERENCES habtrack_categories (user_id, id) ON DELETE SET NULL (category_id);

-- fintrack_expenses
ALTER TABLE fintrack_expenses DROP CONSTRAINT fintrack_expenses_category_id_fkey;
ALTER TABLE fintrack_expenses DROP CONSTRAINT fintrack_expenses_account_id_fkey;
ALTER TABLE fintrack_expenses ADD CONSTRAINT fintrack_expenses_category_fk
    FOREIGN KEY (user_id, category_id) REFERENCES fintrack_categories (user_id, id) ON DELETE SET NULL (category_id);
ALTER TABLE fintrack_expenses ADD CONSTRAINT fintrack_expenses_account_fk
    FOREIGN KEY (user_id, account_id) REFERENCES fintrack_accounts (user_id, id) ON DELETE SET NULL (account_id);

-- fintrack_savings
ALTER TABLE fintrack_savings DROP CONSTRAINT fintrack_savings_account_id_fkey;
ALTER TABLE fintrack_savings DROP CONSTRAINT fintrack_savings_from_account_id_fkey;
ALTER TABLE fintrack_savings ADD CONSTRAINT fintrack_savings_account_fk
    FOREIGN KEY (user_id, account_id) REFERENCES fintrack_accounts (user_id, id) ON DELETE SET NULL (account_id);
ALTER TABLE fintrack_savings ADD CONSTRAINT fintrack_savings_from_account_fk
    FOREIGN KEY (user_id, from_account_id) REFERENCES fintrack_accounts (user_id, id) ON DELETE SET NULL (from_account_id);

-- fintrack_account_checks
ALTER TABLE fintrack_account_checks DROP CONSTRAINT fintrack_account_checks_account_id_fkey;
ALTER TABLE fintrack_account_checks ADD CONSTRAINT fintrack_account_checks_account_fk
    FOREIGN KEY (user_id, account_id) REFERENCES fintrack_accounts (user_id, id) ON DELETE CASCADE;

-- fintrack_investments (RESTRICT becomes NO ACTION: same refusal, but checked
-- after a whole statement, so deleting a user can cascade through everything)
ALTER TABLE fintrack_investments DROP CONSTRAINT fintrack_investments_holding_id_fkey;
ALTER TABLE fintrack_investments DROP CONSTRAINT fintrack_investments_account_id_fkey;
ALTER TABLE fintrack_investments ADD CONSTRAINT fintrack_investments_holding_fk
    FOREIGN KEY (user_id, holding_id) REFERENCES fintrack_holdings (user_id, id);
ALTER TABLE fintrack_investments ADD CONSTRAINT fintrack_investments_account_fk
    FOREIGN KEY (user_id, account_id) REFERENCES fintrack_accounts (user_id, id) ON DELETE SET NULL (account_id);

-- fintrack_income
ALTER TABLE fintrack_income DROP CONSTRAINT fintrack_income_source_id_fkey;
ALTER TABLE fintrack_income DROP CONSTRAINT fintrack_income_account_id_fkey;
ALTER TABLE fintrack_income DROP CONSTRAINT fintrack_income_holding_id_fkey;
ALTER TABLE fintrack_income DROP CONSTRAINT fintrack_income_category_id_fkey;
ALTER TABLE fintrack_income ADD CONSTRAINT fintrack_income_source_fk
    FOREIGN KEY (user_id, source_id) REFERENCES fintrack_income_sources (user_id, id);
ALTER TABLE fintrack_income ADD CONSTRAINT fintrack_income_account_fk
    FOREIGN KEY (user_id, account_id) REFERENCES fintrack_accounts (user_id, id) ON DELETE SET NULL (account_id);
ALTER TABLE fintrack_income ADD CONSTRAINT fintrack_income_holding_fk
    FOREIGN KEY (user_id, holding_id) REFERENCES fintrack_holdings (user_id, id) ON DELETE SET NULL (holding_id);
ALTER TABLE fintrack_income ADD CONSTRAINT fintrack_income_category_fk
    FOREIGN KEY (user_id, category_id) REFERENCES fintrack_categories (user_id, id) ON DELETE SET NULL (category_id);

-- fintrack_transfers
ALTER TABLE fintrack_transfers DROP CONSTRAINT fintrack_transfers_from_account_id_fkey;
ALTER TABLE fintrack_transfers DROP CONSTRAINT fintrack_transfers_to_account_id_fkey;
ALTER TABLE fintrack_transfers ADD CONSTRAINT fintrack_transfers_from_fk
    FOREIGN KEY (user_id, from_account_id) REFERENCES fintrack_accounts (user_id, id);
ALTER TABLE fintrack_transfers ADD CONSTRAINT fintrack_transfers_to_fk
    FOREIGN KEY (user_id, to_account_id) REFERENCES fintrack_accounts (user_id, id);

-- fintrack_budgets
ALTER TABLE fintrack_budgets DROP CONSTRAINT fintrack_budgets_category_id_fkey;
ALTER TABLE fintrack_budgets ADD CONSTRAINT fintrack_budgets_category_fk
    FOREIGN KEY (user_id, category_id) REFERENCES fintrack_categories (user_id, id) ON DELETE CASCADE;

-- fintrack_recurring
ALTER TABLE fintrack_recurring DROP CONSTRAINT fintrack_recurring_account_id_fkey;
ALTER TABLE fintrack_recurring DROP CONSTRAINT fintrack_recurring_category_id_fkey;
ALTER TABLE fintrack_recurring DROP CONSTRAINT fintrack_recurring_source_id_fkey;
ALTER TABLE fintrack_recurring DROP CONSTRAINT fintrack_recurring_holding_id_fkey;
ALTER TABLE fintrack_recurring ADD CONSTRAINT fintrack_recurring_account_fk
    FOREIGN KEY (user_id, account_id) REFERENCES fintrack_accounts (user_id, id) ON DELETE SET NULL (account_id);
ALTER TABLE fintrack_recurring ADD CONSTRAINT fintrack_recurring_category_fk
    FOREIGN KEY (user_id, category_id) REFERENCES fintrack_categories (user_id, id) ON DELETE CASCADE;
ALTER TABLE fintrack_recurring ADD CONSTRAINT fintrack_recurring_source_fk
    FOREIGN KEY (user_id, source_id) REFERENCES fintrack_income_sources (user_id, id) ON DELETE CASCADE;
ALTER TABLE fintrack_recurring ADD CONSTRAINT fintrack_recurring_holding_fk
    FOREIGN KEY (user_id, holding_id) REFERENCES fintrack_holdings (user_id, id) ON DELETE CASCADE;
