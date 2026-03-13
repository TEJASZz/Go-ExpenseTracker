# Go Expense Tracker

Single-user local expense tracker built to learn Go web development with:

- `net/http`
- `html/template`
- `database/sql`
- SQLite via `modernc.org/sqlite`

## Features

- Dashboard with current-month income, expenses, and net cash flow
- Category CRUD for income and expense categories
- Entry CRUD with filters by month, kind, and category
- Monthly summary reports
- Monthly budgets for expense categories

## Run

```bash
go run ./cmd/web
```

Open `http://localhost:8080`.

## Environment Variables

- `PORT` default `8080`
- `DB_PATH` default `data/expense-tracker.db`
- `APP_CURRENCY` default `USD`
- `APP_ENV` default `development`

## Test

```bash
go test ./...
```

## Local Agent Library

The upstream `agency-agents` repository is cloned locally at `third_party/agency-agents`.

- Browse the upstream docs at `third_party/agency-agents/README.md`
- Pull the latest changes with `git -C third_party/agency-agents pull`

## Project Layout

- `cmd/web` application entrypoint
- `internal/config` environment configuration
- `internal/domain` money parsing and core types
- `internal/store` SQLite persistence and reporting queries
- `internal/web` handlers, templates, and static assets
- `third_party/agency-agents` local clone of the reusable agent library
