# SelfOps

SelfOps is an early-stage project for managing personal finances and recurring tasks in one place. It is a private, invite-only app: people sign in with Google, but only Gmail addresses the admin has allowed can get in, and each person sees only their own data.

**What works today:** HabTrack, with tasks (daily, weekly and long term), repeating tasks, categories, status tracking, a dashboard, and a deadline calendar; FinTrack, with linked accounts (balances follow your entries), transfers, holdings with buys and sells, budgets, recurring items, net worth and a money dashboard; and a Chat Agent for tasks, money entries and financial summaries.

| Part | Stack |
| --- | --- |
| `Frontend/` | React 19, Vite, Tailwind CSS 4 |
| `Backend/` | Go (standard library plus `pgx`), PostgreSQL 15 or newer (17 in Compose) |

## Run locally

Use Node.js 22.12 or newer with npm, Go 1.25 or newer, and Docker Compose for local PostgreSQL.

### 1. Database and configuration

From `Backend`, copy the example settings and start PostgreSQL.

```sh
cp -n .env.example .env
docker compose up -d --wait
```

Fill in the sign-in settings in `Backend/.env` (see [Google sign-in](#google-sign-in)). The password in `.env.example` is for local development only.

### 2. API

```sh
cd Backend
go run ./cmd/api
```

It loads `.env` automatically (existing environment variables win), waits briefly for PostgreSQL, creates or updates the tables, and starts on `127.0.0.1:8080`. Stop it with Ctrl+C: it finishes in-flight requests first.

| Variable | Default | Meaning |
| --- | --- | --- |
| `DATABASE_URL` | unset | PostgreSQL connection string. Without it `/habtrack/*` answers `503`. |
| `GOOGLE_CLIENT_ID`, `AUTH_ALLOWED_EMAIL`, `JWT_SECRET` | unset | Sign-in settings. All three are required, otherwise HabTrack stays closed. `AUTH_ALLOWED_EMAIL` is the admin. |
| `PORT` | `8080` | Port to listen on. |
| `BIND_ADDR` | `127.0.0.1` | Address to bind. Use `0.0.0.0` inside a container. |
| `STATIC_DIR` | unset | A built frontend (`Frontend/dist`) to serve from the API, with client-side routes handled. |
| `TRUST_PROXY` | unset | Set to `1` only behind a reverse proxy you control, so rate limiting uses `X-Forwarded-For`. |

Health checks: `GET /health` returns `{"status":"ok"}` when the API is up; `GET /health/ready` also checks PostgreSQL (`200` or `503`).

### 3. Frontend

```sh
cd Frontend
npm ci
npm run dev
```

Open [localhost:5173](http://localhost:5173/). Vite proxies `/auth/`, `/habtrack/`, `/fintrack/` and `/chat/` to the API on port 8080, so the browser only talks to one origin.

## Google sign-in

In `Backend/.env`:

- `GOOGLE_CLIENT_ID`: an OAuth **Web application** client ID from Google Auth Platform. Add the frontend origin (for example `http://localhost:5173`) as an authorized JavaScript origin.
- `AUTH_ALLOWED_EMAIL`: the admin's exact email address (any Google account). The admin is the only one who can open **Manage users** (profile menu, top right) and give other **Gmail** addresses access; everyone else needs to be added there before they can sign in. Records saved before accounts existed are handed to the admin on the first start. Each person's tasks and money records are private to them, enforced in every query and by the database's foreign keys. Disabling a user locks them out on their next request; removing a user deletes their records.
- `JWT_SECRET`: 32 random bytes in standard Base64 (`openssl rand -base64 32`).

Restart the API after editing. Health endpoints are public; everything under `/habtrack` needs a token.

**Sessions.** `POST /auth/google` takes `{"credential":"<Google ID token>"}` and returns `{"access_token", "token_type":"Bearer", "expires_in":900}`.

- An access token lasts **15 minutes**; `expires_in` always matches the real lifetime.
- `POST /auth/refresh` (with the current token) returns a new one. The frontend does this in the background about a minute before expiry, so you are not signed out mid-edit.
- A sign-in can be refreshed for at most **12 hours**, after which you sign in with Google again.
- `POST /auth/logout` revokes the whole session on the server. Revocations are kept in memory, so they reset when the API restarts (tokens still expire on their own within 15 minutes).
- `POST /auth/google` is rate limited to 10 attempts per minute per client.
- The browser keeps the token in `sessionStorage` (per tab, cleared when the tab closes).

## HabTrack API

All routes are under `/habtrack`. Bodies and responses are JSON; times are RFC 3339. Errors look like `{"error":"..."}`.

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/habtrack/tasks` | Create a task (`title`, `type` required) |
| `GET` | `/habtrack/tasks` | List tasks (filters below); total matches in the `X-Total-Count` header |
| `GET` | `/habtrack/tasks/{id}` | Get one task |
| `PATCH` | `/habtrack/tasks/{id}` | Edit fields (see "Editing") |
| `PATCH` | `/habtrack/tasks/{id}/status` | Change status only |
| `DELETE` | `/habtrack/tasks/{id}` | Delete a task |
| `POST` `GET` | `/habtrack/categories` | Create / list categories |
| `GET` `PATCH` `DELETE` | `/habtrack/categories/{id}` | Read / edit / delete a category (its tasks are kept, uncategorized) |
| `GET` | `/habtrack/summary` | Counts by status and type, plus the overdue count |
| `GET` | `/habtrack/options` | Allowed task types and statuses |

**Task fields.** `type` is `daily`, `weekly` or `long_term` (which needs a `deadline`). `status` is `pending` (default), `started`, `stalled`, `partially_done` or `done`. `created_at` is set by the server, and `completed_at` is set exactly while a task is `done`.

**List filters.** `type`, `status`, `category_id`, `uncategorized=true`, `due_after`, `due_before`, `overdue=true`, `q` (title contains the text; `%` and `_` match literally), `limit` (default 50, max 200), `offset`. Ordering is nearest deadline first, no deadline last. Extras: `open_first=true` lists unfinished tasks before done ones, `newest_first=true` reverses the deadline order, `series_id` and `include_history=true` are described below.

**Editing (`PATCH`).** Only fields present in the body change. `null` clears `category_id`, `deadline` and `description`; it is rejected for `title`, `type` and `status`. A new deadline cannot be in the past (sending the task's unchanged, already-past deadline is fine, so overdue tasks stay editable).

### Repeating tasks

A `daily` or `weekly` task with `repeat_timezone` (an IANA name such as `Asia/Kolkata`) repeats at the same local time of day, across daylight-saving changes. It needs a `deadline`, which sets that time (if you omit it when creating, it defaults to the end of the day).

- When a new day (or week) starts, the API marks the old row as history (`superseded_at` is set) and creates **one** new row for the current occurrence. Days missed while nothing was running are skipped, not back-filled.
- This runs in a background job (once at start-up, then every minute), never inside a `GET`.
- History rows are hidden from lists and from `/habtrack/summary`. Fetch them with `include_history=true`, or all occurrences of one task with `series_id=<id>` (`series_id` is on every occurrence).
- Edits to the current occurrence carry forward to later ones. Switching a task to `long_term` stops it repeating. A past occurrence cannot be made to repeat.
- Deleting the current occurrence stops the series; earlier history rows stay.

```sh
curl -H "Authorization: Bearer $ACCESS_TOKEN" -X POST localhost:8080/habtrack/tasks \
  -d "{"title":"Read 20 pages","type":"daily","deadline":"$(date -u -d '+1 day' +%FT%TZ)"}"
```

## FinTrack

FinTrack connects money across tables, so balances and totals follow what you record instead of being typed twice.

**How the pieces fit**

- **Accounts** are bank accounts, savings accounts, cash, wallets, **credit cards and loans**. You enter a starting balance (or the amount owed) once. After that the balance is *computed*: opening balance + income, refunds and returns received − expenses ± buys and sells ± savings and transfers. Accounts can go below zero (overdraft), and a card or loan shows what you owe. **Check** on the Accounts page compares an account with the real bank balance, keeps the difference as history and corrects the balance, so unrecorded money shows up instead of hiding.
- Income, expenses, buys/sells and recurring items can each name an **account**. Without one they change no balance.
- **Savings** are transfers into an account of type *Savings account* (optionally out of another account). **Transfers** cover bank to wallet, ATM withdrawals, card payments, a loan received (loan to bank) and a loan repaid. None of these are income or expenses.
- **Income** has four kinds: *earned* and *other* (each picks a managed **income source**, so "Salary", "salary" and "Salery" are never split), *return* (interest, dividends, rent: tied to the holding that paid it) and *refund* (refunds, reimbursements, cashback: reduce spending in a category and are not income).
- **Holdings** are what you own (a fund, stock, FD, gold). Every SIP instalment or purchase is a **buy** and every sale a **sell** (on *Buy / sell*), so one holding has many contributions and you update its current value in one place. Holdings also keep an optional interest rate and maturity date. Rule: anything whose value you track (FDs, gold, PPF too) is an investment; Savings is only money moved into a savings account.
- **Budgets** set a monthly limit per category. **Recurring** items (rent, subscriptions, a monthly SIP, salary) become real entries when they fall due; opening the dashboard catches up any missed dates.
- Every expense needs a **category**. Deleting a category (or income source) asks where to move its entries; leaving expenses uncategorized is an explicit choice.

**Dashboard** (`/dashboard/fintrack`): pick a period (today, this week, this month, this year, all time, or custom days; kept in the address bar). Period cards: where your money went (spending, investments, savings, left over; spending paid from money you already had is reported separately, not as "overspent"), income, spending after refunds, **savings rate**, and spending by category. "As of now" cards, which ignore the period and say so: **net worth** (accounts + investments − what you owe), accounts, investments with total gain or loss, budgets for this month, and a six-month trend. The average monthly spend uses only completed months, so early in a month it does not read low.

| Page | What you enter |
| --- | --- |
| Income / Other income | Earned money; gifts and other non-earnings, each with a source |
| Returns | Interest, dividends, rent from a holding |
| Refunds | Refunds, reimbursements, cashback (they reduce spending) |
| Expenses | What you spent, with a category and optionally the account it came from |
| Holdings | Each investment once: type, current value, rate, maturity |
| Buy / sell | Every purchase or sale of a holding |
| Savings | Money moved into a savings account |
| Transfers | Money moved between your own accounts |
| Accounts | Accounts, cards and loans; balance check |
| Budgets, Recurring | Monthly limits; rent, SIPs, salary |
| Categories, Income sources | The managed lists |

Amounts are in rupees in the screens and stored as whole **paise** (`*_minor`), so sums are exact. Dates are plain `YYYY-MM-DD` days. Amounts are INR only.

**Upgrading:** migration `0005` converts existing data in place. Account balances stay exactly as you typed them; spelling variants of an income source become one source; old "Cashback/Refund/Reimbursement" rows become refunds; investment rows with the same name become one holding with a buy per old row (its value is the sum of the values you had entered). Old "Loan received" and "Sale" rows stay as *other income*; review them and replace them with a transfer or a sell.

On the FinTrack dashboard, choose **Export all to Excel** to download a dated workbook. It includes all records across all dates, with one worksheet for each of the 11 collections. Monetary values are numeric rupee amounts.

### FinTrack API

All routes are under `/fintrack` and need a token. Each collection (`categories`, `income-sources`, `accounts`, `income`, `expenses`, `holdings`, `investments` (buys and sells), `savings`, `transfers`, `budgets`, `recurring`) has the same four routes:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/fintrack/{collection}` | List, newest first; total in `X-Total-Count`. Filters: `from`, `to` (inclusive days), `limit` (default 50, max 200), `offset`, plus `category_id`, `account_id` (either side of a transfer or saving), `holding_id`, `kind` (income: `earned\|other\|return\|refund`; investments: `buy\|sell`; sources: `earned\|other`), `type` (holdings) |
| `GET` | `/fintrack/{collection}/{id}` | Fetch one record, including linked names and computed fields. |
| `POST` | `/fintrack/{collection}` | Create |
| `PUT` | `/fintrack/{collection}/{id}` | Replace every editable field |
| `PATCH` | `/fintrack/{collection}/{id}` | Save edited fields using the original record snapshot and the complete edited input (`original` and `changes`). A stale snapshot returns `409`. |
| `PUT` | `/fintrack/budgets` | Create or update the budget for the supplied category. |
| `DELETE` | `/fintrack/{collection}/{id}` | Delete. Something still in use answers `409` (an account with transfers, a holding with buys or sells, a category or source with entries). For categories and sources add `?reassign_to=ID` to move the entries first, or `?uncategorize=true` (categories only) to leave expenses without a category |
| `POST` | `/fintrack/accounts/{id}/reconcile` | `{"balance_minor": n, "checked_on": "YYYY-MM-DD"}`: compare with the real balance, record the drift, correct the balance |
| `POST` | `/fintrack/recurring/run` | Create entries for every active rule that is due (`?today=`); idempotent |
| `GET` | `/fintrack/summary` | Dashboard totals for `from`/`to` (none = all time). `today` is your date (monthly average, budgets, trend) |

Fields: income `kind`, `source_id` (earned/other), `holding_id` (return), `category_id` (refund), `account_id`, `amount_minor`, `received_on`, `note`; expense `category_id` (required), `account_id`, `amount_minor`, `spent_on`, `note`; holding `name`, `type`, `current_value_minor`, `interest_rate_bp`, `maturity_date`, `note`; investment `holding_id`, `kind` (`buy`/`sell`), `account_id`, `amount_minor`, `txn_on`, `note`; saving `account_id` (a savings account), `from_account_id`, `amount_minor`, `saved_on`, `note`; transfer `from_account_id`, `to_account_id`, `amount_minor`, `transferred_on`, `note`; account `name`, `kind` (`bank`, `savings`, `cash`, `wallet`, `credit_card`, `loan`, `other`), `opening_balance_minor` (amount owed for cards and loans); budget `category_id`, `amount_minor`; recurring `name`, `kind` (`expense`, `income`, `investment`), `amount_minor`, `frequency`, `next_due_on`, `active`, plus `category_id`/`source_id`/`holding_id`/`account_id`; category `name`, `color`; income source `name`, `kind`.

## Chat Agent

The **Chat Agent** page (`/dashboard/chat`) lets you manage tasks and money records in plain language: "add a daily task to read 20 pages, repeat every day", "what is overdue?", "mark the thesis task as started". The API runs the conversation with Google Gemini and applies the changes itself through the same rules as the task forms.

1. Create a free key at <https://aistudio.google.com/apikey>.
2. Put it in `Backend/.env` as `GEMINI_API_KEY=...` and restart the API. The key stays on the server; the browser never sees it.
3. Optional: `GEMINI_MODEL` (default `gemini-3.5-flash-lite`). Google retires models from time to time; if chat starts failing with "rejected the request", check the current free models at <https://ai.google.dev/gemini-api/docs/models> and set this.

What the agent can do: create, edit and finish tasks (type, status, category, deadline, repeat), create categories, and look up tasks and totals. FinTrack chat can list and edit all 11 collections, record new entries, set category budgets and reconcile account balances. Ask “draft a ₹250 Food expense” for an editable form, or “show my spending this month” for category and budget breakdowns. Record lists support inline edits. Saved changes show linked account balances. Chat has no delete tools. The `money_enabled` flag on `/chat/status` indicates whether FinTrack tools are available. Endpoints (behind sign-in): `GET /chat/status`, `POST /chat/messages`. The browser keeps the conversation until sign-out or tab closure. Authenticated chat requests and draft submissions carry retry keys. PostgreSQL keeps a receipt to prevent duplicate writes. Response payloads are eligible for cleanup after 24 hours and are cleared on subsequent keyed requests. A retry with an unknown outcome asks you to check the ledger.

Privacy and limits: your messages and the task and financial details the model reads are sent to Google. Free-tier prompts may be used by Google to improve its products (check the current Gemini API terms before putting sensitive data in). The free tier allows only a few requests per minute, so the API answers 429 "busy" when Google does, and limits each signed-in client to 12 chat messages a minute.

## Database migrations

SQL files in `Backend/migrations` are applied in name order on start-up, each in its own transaction and recorded in `schema_migrations`, with a lock so two API instances starting together do not collide. Migrations are **forward-only**: add a new numbered file instead of editing a released one. Migration `0003` also hides history rows left behind by the old repeat behaviour (nothing is deleted).

## Tests and checks

```sh
# Backend (from Backend)
go vet ./...
go test ./...

# PostgreSQL tests are skipped unless TEST_DATABASE_URL is set. Each test creates and drops its own schema.
TEST_DATABASE_URL='postgres://selfops:selfops_local_dev@127.0.0.1:5432/selfops_test?sslmode=disable' go test ./...

# Frontend (from Frontend): lint, formatting, unit tests, production build
npm run check
```

CI (`.github/workflows/ci.yml`) runs all of this, plus `gofmt`, `golangci-lint`, `govulncheck` and `npm audit`, on every push and pull request. See [CONTRIBUTING.md](CONTRIBUTING.md).

## Production

Build one image that serves the API and the built frontend:

```sh
docker build -t selfops .
docker run --rm -p 8080:8080 --env-file Backend/.env \
  -e DATABASE_URL='postgres://USER:PASSWORD@HOST:5432/selfops?sslmode=require' selfops
```

Run it behind HTTPS (a reverse proxy or your host's TLS), and add that public origin to your Google OAuth client. Set `TRUST_PROXY=1` when a proxy sits in front. The API sends security headers on every response and a Content-Security-Policy for the app page that allows only SelfOps itself and Google sign-in. Without Docker, run `npm run build` in `Frontend` and start the API with `STATIC_DIR=../Frontend/dist`.

## Project layout

```text
Backend/
  cmd/api/            entry point: config, routes, graceful shutdown
  internal/auth/      Google sign-in, access tokens, refresh, logout
  internal/habtrack/  model (rules), handler (HTTP), postgres (SQL), tests
  internal/httpx/     logging, recovery, security headers, rate limit, static files
  internal/database/  migration runner
  migrations/         forward-only SQL files
Frontend/src/
  App.jsx             routes, sign-in redirects, 404, error boundary
  features/auth/      Login, session storage, background token refresh
  features/habtrack/  dashboard, tasks, categories, calendar, API client
  shared/             router, data hook, form fields, UI pieces, shared CSS
```
