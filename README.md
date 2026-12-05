# SelfOps

SelfOps is an early-stage project for managing personal finances and recurring tasks in one place. The current implementation includes a React homepage, a placeholder dashboard, and a Go API health check.

## Planned features

- **FinTrack** for income, expenses, savings, and investments.
- **HabTrack** for recurring tasks, categories, status tracking, and a calendar.
- **Chat Agent** for working with FinTrack and HabTrack through conversation, including creating tasks.

## Run locally

Use Node.js 22.12 or newer with npm, and Go 1.22 or newer.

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

The API listens on port `8080` by default. Set the `PORT` environment variable to override it.

`GET /health` returns HTTP `200 OK` and `{"status":"ok"}`.

```sh
curl http://localhost:8080/health
```

From `Backend`, run `go test ./...` to test the API.
