# Contributing

## Setup

Follow "Run locally" in the [README](README.md). You need Node.js 22.12+, Go 1.25+ and Docker Compose.

## Before you push

CI runs these; run them locally first.

```sh
# Backend (from Backend/; TEST_DATABASE_URL makes the PostgreSQL tests run instead of skipping)
gofmt -l .            # should print nothing
go vet ./...
TEST_DATABASE_URL=postgres://selfops:selfops_local_dev@127.0.0.1:5432/selfops_test?sslmode=disable go test ./...

# Frontend (from Frontend/)
npm run check         # lint + format check + tests + build
```

`npm run format` fixes formatting. The `selfops_test` database must exist (`docker compose exec postgres createdb -U selfops selfops_test`).

## Conventions

- **Backend.** Standard library first. Handlers parse and respond; rules live in `model.go`; SQL lives in `postgres.go`. Test rules with plain unit tests and HTTP behaviour with the in-memory fake store in `handler_test.go`; use PostgreSQL tests for SQL.
- **Migrations are forward-only.** Never edit a released file in `Backend/migrations`; add the next numbered one. Each file runs in its own transaction.
- **Frontend.** One folder per feature under `src/features`. Keep logic that has no JSX in plain `.js` files so it can be unit-tested (see `taskForm.js`, `taskQuery.js`, `dates.js`). Server data goes through `useApi` + `useQuery`; the address bar is the source of truth for filters and the selected day (`useSearchParams`).
- **Styling.** Use Tailwind utility classes for layout and new components. `src/shared/workspace.css` holds the shared form, list and dialog primitives; extend those classes rather than duplicating them.
- Keep commits focused, and add or update a test with each behaviour change.
