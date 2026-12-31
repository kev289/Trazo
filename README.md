# Trazo

An IMS (inventory management system) with a vector database to fix the poor traceability of consumables inventory. It is built for administrative and maintenance areas that keep their inventory in Excel or on paper today, without really knowing what they have, what they use and what they need to buy.

The full specification (scope by version, data model, architecture and decisions) is in [docs/specification.md](docs/specification.md).

## Goals

- Record every stock in and stock out of consumables in a simple way.
- Know the stock per site and product at any time.
- Warn when a product drops below its minimum stock.
- Find products even when they are written differently ("guaya 2020", "gualla 2020", "ref 202089") and avoid duplicates.

## Stack

| Layer | Technology |
|-------|------------|
| API | Go, `net/http` from the standard library |
| Database | PostgreSQL with `pg_trgm` and `pgvector` |
| Queries | `sqlc` (SQL to typed Go code) |
| Frontend | React + Vite + TypeScript + TanStack Query + React Router + react-i18next, custom CSS |
| Local environment | Docker Compose |

## Architecture

A modular monolith in a monorepo. Each API module is split into three layers:

```
handler  (HTTP: reads the request and responds with JSON)
   ↓
service  (business rules)
   ↓
repo     (SQL generated with sqlc)
```

Core decisions:

- **Movements are the source of truth.** Stock is updated in the same transaction that records the movement, so they never drift apart.
- **Multi-tenant with `org_id`** on the tables, to serve several organizations from the same database.
- **Alerts worker**: a goroutine with a `ticker` periodically checks the minimum stock.
- **Hybrid search**: first `pg_trgm` for typos and references; later embeddings with `pgvector` and a local model to search by meaning.
- **Everything in English, the UI in two languages.** Code, database, docs and commits are in English. The app's texts go through i18n, with Spanish (default) and English.

## Structure

```
trazo/
├── api/
│   ├── cmd/server/main.go        # server startup
│   ├── internal/
│   │   ├── products/             # handler.go, service.go, repo.go
│   │   ├── movements/
│   │   ├── sites/
│   │   ├── alerts/worker.go      # minimum stock check
│   │   ├── auth/                 # sign-up, login, sessions and middleware
│   │   ├── users/                # user management (admin only)
│   │   └── platform/             # config, db, httpjson, middleware
│   ├── db/
│   │   ├── migrations/           # schema SQL
│   │   ├── queries/              # SQL that sqlc reads
│   │   └── seeds/                # sample data for development
│   └── sqlc.yaml
├── web/
│   └── src/
│       ├── i18n/                 # i18n setup and the es / en texts
│       ├── lib/                  # HTTP client, error messages, number format
│       ├── components/           # Dock, Logo, Layout, Field, LanguageSwitcher, loading and error states
│       ├── features/             # auth, products, settings, movements, scanner
│       └── styles.css            # palette and styles
└── docker-compose.yml            # Postgres with pg_trgm and pgvector
```

## How to run it

```bash
# Database
docker compose up -d

# Migrations (create the tables). Uses goose without installing it.
cd api
go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 \
  -dir db/migrations postgres "postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable" up
# To roll them all back: change "up" to "reset"

# API (in development, with dev mode on; see "Login and sessions")
export DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
export TRAZO_DEV_MODE=true
go run ./cmd/server
# GET http://localhost:8080/health

# Tests (the integration ones use the local database)
export TRAZO_TEST_DATABASE_URL="$DATABASE_URL"
go test ./...

# Frontend (with the API running on :8080)
cd ../web
npm install
npm run dev
# http://localhost:5173
```

In development, Vite forwards `/api/*` to the API (`/api/products` → `localhost:8080/products`). That way the browser sees the frontend and the API as the same site and the session cookie works without setting up CORS.

> **If you had a database from before the English rename:** the tables used to have Spanish names, and the migrations were rewritten in place. Start from an empty database with `goose ... reset` and then `up`, or with `docker compose down -v` and `docker compose up -d`. The data in it is lost (it was only development data).

## Login and sessions

- `POST /auth/signup` creates a company, its first site and the admin user, and leaves the session started.
- `POST /auth/login` and `POST /auth/logout` start and end the session. The session travels in the `trazo_session` cookie (HttpOnly, Secure, SameSite=Lax) and lasts 7 days.
- `GET /me` returns the user, their organization and their site.
- `GET /users`, `POST /users` and `POST /users/{id}/deactivate` are admin only.
- Any route that is not public requires a session (401). A role without permission gets 403.

Try it with curl:

```bash
curl -c cookies.txt -X POST localhost:8080/auth/signup \
  -d '{"company":"Demo Stationery","name":"Ana","email":"ana@demo.test","password":"safe-password-123"}'
curl -b cookies.txt localhost:8080/me
```

**Dev mode** (`TRAZO_DEV_MODE=true`): accepts the `X-Org-ID` header on requests without a session, as before login existed (`scripts/smoke_products.sh` uses it), and the cookie goes without `Secure` so it works with `http://localhost`. It is off by default: never turn it on in production.

## Errors and translations

Every API error has the same shape:

```json
{ "code": "invalid_input", "message": "some fields have problems", "details": { "sku": "required" } }
```

`code` and the values in `details` are fixed codes, and `message` is English for developers. The frontend never shows `message`: it looks up `code` in `web/src/i18n/locales/` and shows the text in the user's language. To add a language, copy `es.ts`, translate it, and register it in `web/src/i18n/index.ts`.

## Status

Under construction. Done: migrations, products, multi-tenant login, user management and the base frontend (sign-in, sign-up, products and settings) in Spanish and English. Next up: movements and sites.
