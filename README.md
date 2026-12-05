# SelfOps

SelfOps is an early-stage project for managing personal finances and recurring tasks in one place. The current implementation includes a React homepage, a protected HabTrack dashboard, and a Go API health check.

## Planned features

- **FinTrack** for income, expenses, savings, and investments.
- **HabTrack** for recurring tasks, categories, status tracking, and a calendar.
- **Chat Agent** for working with FinTrack and HabTrack through conversation, including creating tasks.

## Run locally

Use Node.js 22.12 or newer with npm, Go 1.25 or newer, and Docker Compose for local PostgreSQL.

### Frontend

From the repository root, run the React, Vite, and Tailwind CSS frontend.

```sh
cd Frontend
npm ci
npm run dev
```

Open [localhost:5173](http://localhost:5173/). Run `npm run build` from `Frontend` to produce the production build.

### Backend

In a separate terminal, start the Go API from the repository root.

```sh
cd Backend
go run ./cmd/api
```

The API binds to loopback on port `8080` by default. Set the `PORT` environment variable to override it.

`GET /health` returns HTTP `200 OK` and `{"status":"ok"}`.

```sh
curl http://localhost:8080/health
```

From `Backend`, run `go test ./...` to test the API.

### PostgreSQL

From `Backend` in WSL, copy `.env.example` to `.env` on first setup and start the database.

```sh
cp -n .env.example .env
docker compose up -d --wait
```

Start the API from `Backend` in PowerShell or WSL. It loads `.env` from that directory automatically. Existing environment variables take precedence.

```sh
go run ./cmd/api
```

`GET /health/ready` returns HTTP `200 OK` when the backend can connect to PostgreSQL and `503 Service Unavailable` otherwise. `GET /health` continues to check whether the API is running.

## HabTrack API

The API creates its tables automatically on start-up (SQL files in `Backend/migrations`, applied once each) when `DATABASE_URL` is set. All routes are under `/habtrack`; bodies and responses are JSON, times are RFC 3339.

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/habtrack/tasks` | Create a task (`title`, `type` required) |
| `GET` | `/habtrack/tasks` | List tasks; filters `type`, `status`, `category_id`, `uncategorized`, `due_before`, `due_after`, `overdue`, `q`, `limit`, `offset` |
| `GET` | `/habtrack/tasks/{id}` | Get one task |
| `PATCH` | `/habtrack/tasks/{id}` | Edit fields; `null` clears `category_id` or `deadline` |
| `PATCH` | `/habtrack/tasks/{id}/status` | Change status only |
| `DELETE` | `/habtrack/tasks/{id}` | Delete a task |
| `POST` `GET` | `/habtrack/categories` | Create / list categories |
| `GET` `PATCH` `DELETE` | `/habtrack/categories/{id}` | Read / edit / delete a category (its tasks are kept) |
| `GET` | `/habtrack/summary` | Counts by status and type, plus overdue count |
| `GET` | `/habtrack/options` | Allowed task types and statuses |

Task `type`: `daily`, `weekly`, `long_term` (needs a `deadline`). Task `status`: `pending` (default), `started`, `stalled`, `partially_done`, `done`. `created_at` is set by the server; `completed_at` is set while a task is `done`.

```sh
curl -H "Authorization: Bearer $ACCESS_TOKEN" -X POST localhost:8080/habtrack/tasks \
  -d '{"title":"Read 20 pages","type":"daily","deadline":"2026-12-06T21:00:00Z"}'
```

PostgreSQL tests are skipped unless `TEST_DATABASE_URL` points at a PostgreSQL database with permission to create schemas. Each test creates and removes its own schema.

```sh
TEST_DATABASE_URL=postgres://selfops:selfops_local_dev@127.0.0.1:5432/selfops_test?sslmode=disable go test ./...
```

## Google sign-in

HabTrack is single-owner. In Backend/.env set GOOGLE_CLIENT_ID to a Google OAuth Web application client ID and AUTH_ALLOWED_EMAIL to the owner's exact Gmail address. Set JWT_SECRET to 32 random bytes encoded in standard Base64 (generate locally with `openssl rand -base64 32`). Restart the API after editing. Incomplete auth configuration disables access to HabTrack. Health endpoints are public.

Register the frontend origin in Google Auth Platform. A Google Identity Services client sends its ID token to `POST /auth/google` as JSON `{"credential":"<Google ID token>"}`. Use the returned access_token in the Authorization header with the Bearer scheme for every HabTrack request. Sign in again after 15 minutes. Open /login in the frontend. Vite proxies /auth/ and /habtrack/ to the API on port 8080. The browser stores the JWT in sessionStorage so same-tab navigation and refresh preserve the original session expiry. Signing out clears the stored session.
