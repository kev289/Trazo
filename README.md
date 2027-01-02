# Trazo

An IMS (inventory management system) with a vector database to fix the poor traceability of consumables inventory. It is built for administrative and maintenance areas that keep their inventory in Excel or on paper today, without really knowing what they have, what they use and what they need to buy.

The full specification (scope by version, data model, architecture and decisions) is in [docs/specification.md](docs/specification.md). Every library and tool, and where in the code each one is used, is mapped in [docs/tech-stack.md](docs/tech-stack.md).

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
| Frontend | React + Vite + TypeScript + TanStack Query + React Router + react-i18next, Tailwind CSS 4 |
| Tests | Go `testing` (with a real Postgres) · Vitest + React Testing Library |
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
- **Alerts worker**: a goroutine that checks a product as soon as its stock changes (Postgres `LISTEN`/`NOTIFY`), plus a periodic sweep as a safety net.
- **Hybrid search**: first `pg_trgm` for typos and references; later embeddings with `pgvector` and a local model to search by meaning.
- **Everything in English, the UI in two languages.** Code, database, docs and commits are in English. The app's texts go through i18n, with Spanish (default) and English.

## Structure

```
trazo/
├── api/
│   ├── cmd/server/main.go        # server startup
│   ├── internal/
│   │   ├── products/             # handler.go, service.go, repo.go
│   │   ├── movements/            # stock in/out, transfers and history
│   │   ├── categories/           # categories and their attribute templates
│   │   ├── sites/                # sites: add, rename, deactivate
│   │   ├── labels/               # labels PDF: QR + Code 128 + text
│   │   ├── alerts/               # minimum stock alerts: worker, listener and routes
│   │   ├── auth/                 # sign-up, login, sessions and middleware
│   │   ├── users/                # user management (admin only)
│   │   └── platform/             # config, db, httpjson, middleware
│   ├── tests/integration/        # integration tests (real Postgres), one folder per module
│   ├── db/
│   │   ├── migrations/           # schema SQL
│   │   ├── queries/              # SQL that sqlc reads
│   │   └── seeds/                # sample data for development
│   └── sqlc.yaml
├── web/
│   ├── src/
│   │   ├── components/layout/    # the frame of the app: dock, top bar, user menu
│   │   ├── components/ui/        # pieces any screen uses: select, field, icons, states
│   │   ├── features/             # one folder per topic (products, movements, sites...)
│   │   ├── hooks/                # hooks shared by several features
│   │   ├── lib/                  # HTTP client, error messages, formats, theme, class recipes
│   │   ├── i18n/                 # i18n setup and the es / en texts
│   │   └── styles.css            # design tokens and Tailwind's @theme
│   └── tests/                    # Vitest tests, in the same folders as src/
└── docker-compose.yml            # Postgres with pg_trgm and pgvector
```

Inside a feature, `pages/` holds the screens of a route, `components/` the pieces they are made of and `hooks/` its hooks; the API calls (`api.ts`) and plain logic stay at the feature's root. Imports that leave a folder start with `@/` (`src/`) or `@tests/` (`tests/`).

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
export TRAZO_APP_URL=http://localhost:5173   # goes inside the QR of the labels
export TRAZO_SIGNUP_ENABLED=true             # public sign-up, only on your machine
go run ./cmd/server
# GET http://localhost:8080/health

# Tests (see "Tests" below)
export TRAZO_TEST_DATABASE_URL="$DATABASE_URL"
go test ./...

# Frontend (with the API running on :8080)
cd ../web
npm install
npm run dev
# http://localhost:5173

# Frontend tests (Vitest, no API or browser needed)
npm test
```

## Tests

| Kind | Where | How to run it (from `api/` or `web/`) |
|------|-------|---------------------------------------|
| Go unit tests | Next to the code: `api/internal/<module>/*_test.go` | `go test ./internal/...` |
| Go integration tests | `api/tests/integration/<module>/`, split by topic; shared setup in `api/tests/integration/testutil/` | `TRAZO_TEST_DATABASE_URL=... go test ./tests/integration/...` (skipped without the variable) |
| Frontend tests (Vitest) | `web/tests/`, in the same folders as `web/src/` | `npm test` |
| End-to-end (browser) | `web/e2e/`, when Playwright is added | not yet |

`go test ./...` runs both kinds of Go tests, and `go test -race ./...` also looks for data races. Each integration test creates its own organization with random ids and deletes it at the end, so they can share the development database.

In development, Vite forwards `/api/*` to the API (`/api/products` → `localhost:8080/products`). That way the browser sees the frontend and the API as the same site and the session cookie works without setting up CORS.

> **If you had a database from before the English rename:** the tables used to have Spanish names, and the migrations were rewritten in place. Start from an empty database with `goose ... reset` and then `up`, or with `docker compose down -v` and `docker compose up -d`. The data in it is lost (it was only development data).

## Login and sessions

- `POST /auth/signup` creates a company, its first site and the admin user, and leaves the session started. It only works with `TRAZO_SIGNUP_ENABLED=true`: in production companies are created from the platform console.
- `POST /auth/login` and `POST /auth/logout` start and end the session. The session travels in the `trazo_session` cookie (HttpOnly, Secure, SameSite=Lax); it ends after 7 days without use and 30 days after the login.
- `GET /me` returns the user, their organization and their site. `POST /me/password` changes the password and closes the other sessions; `POST /auth/logout-all` signs out everywhere.
- `GET /users`, `POST /users` and `POST /users/{id}/deactivate` are admin only. An admin invites people by email with `POST /invitations`.
- Any route that is not public requires a session (401). A role without permission gets 403.
- Failed logins are limited per email and per IP, and every request per IP, with the counters in Postgres. Behind a reverse proxy set `TRAZO_TRUST_PROXY=true`.

**Platform console** (`/console` in the web app): for the people who run Trazo, with its own accounts, session and routes under `/console`. It creates companies (with their first site and an invitation for their admin), suspends them and sets their plan, without seeing their inventory. Create your console account on the server (the password is read from the terminal):

```bash
go run ./cmd/console-admin -name "Your name" -email you@example.com
```

Try it with curl:

```bash
curl -c cookies.txt -X POST localhost:8080/auth/signup \
  -d '{"company":"Demo Stationery","name":"Ana","email":"ana@demo.test","password":"safe-password-123"}'
curl -b cookies.txt localhost:8080/me
```

**Dev mode** (`TRAZO_DEV_MODE=true`): accepts the `X-Org-ID` header on requests without a session, as before login existed (`scripts/smoke_products.sh` uses it), and the cookie goes without `Secure` so it works with `http://localhost`. It is off by default: never turn it on in production.

## Movements

Movements are the source of truth: the quantity in `stock_levels` only changes inside the same transaction that records a movement.

- `POST /movements` records a stock in (`in`), a stock out (`out`) or an adjustment (`adjustment`, admin only, with a note). For `in` and `out` the quantity is how many, always positive; the API stores outs as negative.
- `POST /transfers` moves stock from one site to another: two rows (out at the origin, in at the destination) in one transaction, sharing a `transfer_id`.
- `GET /movements?product_id=&site_id=&from=&to=&page=&limit=` is the history, newest first. `from` and `to` are RFC 3339 times; `to` is exclusive.
- `GET /sites` lists the organization's sites.
- Every movement carries an `idempotency_key` made by the client. Sending the same movement again with the same key answers `200` with `"replayed": true` and changes nothing; a new movement answers `201`.
- A stock out larger than the stock answers `409 insufficient_stock` with `details.available`, and nothing is saved.
- An operator only records at, and sees the history of, their own site.

```bash
curl -b cookies.txt -X POST localhost:8080/movements \
  -d '{"product_id":"…","type":"out","quantity":2,"idempotency_key":"9b2f0c1e-7d4a-4c3b-a1e2-5f6d7c8b9a00"}'
```

## Categories and sites

- `GET /categories` lists the categories with their attribute template and how many products use each one. `POST`, `PUT /categories/{id}` and `DELETE /categories/{id}` are admin only.
- A template is a list of fields: `{"key": "diameter_mm", "label": "Diameter", "type": "number", "unit": "mm", "required": true}`. Types: `number`, `text`, `option` (with `options`). Products of the category are validated against it.
- A template change that would break a product that already uses the category answers `409 schema_breaks_products`, with how many products fail and why. A category in use cannot be deleted (`409 category_in_use`).
- `POST /sites`, `PUT /sites/{id}`, `POST /sites/{id}/deactivate` and `/activate` are admin only. A site can be deactivated only when it is not the last active one, has no active users and has no stock. An inactive site takes no movements or new users (`409 site_inactive`), and `GET /sites` leaves it out unless `?include_inactive=true`.
- In the app they live in Settings (admin): Settings › Categories and Settings › Sites. The product form asks for the attributes of the chosen category.
- `GET /products` takes optional filters: `category_id`, `site_id` (count the stock at that site only; without it, every active site) and `stock=low|out|ok`. Each product comes with `stock`, `stock_state` and `stock_by_site`. `out` is 0 or less in scope; `low` is at or below the minimum at some active site (the same rule as the alerts).
- Lists and search use natural order: "Screw M6" comes before "Screw M10". A search ranks an exact SKU or barcode first, then products where the text is a whole token ("M6" in "Screw M6x20", but not in "Screw M60").

## Minimum stock alerts

A product is **low** at a site when the site is active, it has a minimum above 0 and the stock is **at or below** that minimum. The minimum that applies is the site's own one, or else the product's `min_stock` (a minimum of 0 means "no minimum").

- `PUT /products/{id}/sites/{site_id}/min-stock` with `{"min_stock": 4}` gives a site its own minimum, and `{"min_stock": null}` takes it away (admin only). It answers the product's detail, where each stock level has `site_min_stock` (the site's own, or `null`) and `min_stock` (the one that applies). In the app it is on the product's page.
- `GET /alerts` lists the active alerts (the unacknowledged ones first) with `active` and `unacknowledged` counts. An admin sees every site and can add `?site_id=`; an operator sees their own site.
- `POST /alerts/{id}/acknowledge` marks an alert as seen ("I am on it"). It stays active, and gets `409 alert_resolved` once it has closed.
- **Nobody closes an alert by hand.** When the stock goes back above the minimum, the worker resolves it. If it drops again, that is a new alert.

How it works (`api/internal/alerts`):

1. Triggers on `stock_levels`, `products.min_stock` and `sites.active` (migration `0006`) send a `pg_notify` on the channel `stock_changed`. Postgres delivers it only when the transaction commits, so a rolled-back movement wakes nobody.
2. The **listener** keeps one connection with `LISTEN stock_changed` and passes each notification to the **worker**, which gathers them for 100 ms and checks each product + site once.
3. Each check locks the stock row and opens, refreshes or resolves the alert in one transaction. A partial unique index allows one active alert per product + site, so parallel movements or two copies of the API never duplicate one.
4. A **sweep** at startup and every 5 minutes fixes anything a notification did not reach (for example, while the API was down).
5. Every change is pushed over the WebSocket as `alert.opened`, `alert.updated` or `alert.resolved`, only to the screens of that site and to admins, and the app refetches `GET /alerts` (the list and the dock badge). The app also polls every 2 minutes, in case the socket is down.

## Labels and scanning

Each label has a **QR** with the product's link, a **Code 128** barcode of its SKU and the name in text (plus the location when printing a site).

- `GET /labels?products=<id>,<id>` prints chosen products, `?category_id=` a category and `?site_id=` every product with stock at a site (category and site can go together). Optional: `layout=letter-2x5` (10 per sheet, the default) or `letter-3x10` (30 per sheet), and `start=` to begin at a free slot of a sheet already used. It answers a PDF; print it at 100% scale.
- The QR holds `TRAZO_APP_URL/q/<product id>`. In production `TRAZO_APP_URL` must be the real domain, because printed labels keep it. `/q/<id>` is a route of the app that only redirects, so it can stay the same even if the pages move.
- The **Scan** screen (`/scan`) takes a USB scanner (it types like a keyboard and presses Enter) or the camera. It finds the product by its link, SKU or barcode and opens the movements form or the product's page (the person chooses, and the choice is saved in the browser). Opening the QR with the phone's own camera goes to the same place.
- The camera only works on `https://` or `localhost`. To try it from a phone in development you need https (for example a tunnel); over `http://192.168…` the browser does not give access to the camera.

```bash
curl -b cookies.txt "localhost:8080/labels?products=…" -o labels.pdf
```

## Live stock

Every open screen of an organization updates by itself when someone records a movement or a transfer: the product's stock and the history refresh without reloading. A small sign at the top right says "Live" or "Reconnecting…".

- `GET /ws` opens a WebSocket (it needs the session cookie). The server only sends; each message is `{"type": "stock.changed", "data": {"product_id": "…", "type": "out", "levels": [{"site_id": "…", "quantity": 8}]}}`, or an alert event (`alert.opened`, `alert.updated`, `alert.resolved`, see "Minimum stock alerts").
- Events go only to the same organization, only after the movement is saved, and never for a retry with the same idempotency key.
- In production `TRAZO_APP_URL` must be the real domain here too: the socket only accepts browsers coming from that host.
- How it works and what comes next (several API copies with Postgres `LISTEN/NOTIFY`): see "Live stock" in [docs/tech-stack.md](docs/tech-stack.md).

## Errors and translations

Every API error has the same shape:

```json
{ "code": "invalid_input", "message": "some fields have problems", "details": { "sku": "required" } }
```

`code` and the values in `details` are fixed codes, and `message` is English for developers. The frontend never shows `message`: it looks up `code` in `web/src/i18n/locales/` and shows the text in the user's language. To add a language, copy `es.ts`, translate it, and register it in `web/src/i18n/index.ts`.

## Status

v0.1.0 released on 2026-12-31 with the v1 core. Done: migrations, products, categories with attribute templates, sites management, multi-tenant login, user management, movements (in, out, adjustments, transfers and history), labels in PDF, the scan screen, live stock over WebSockets, minimum stock alerts (per site, with a background worker, pushed live) and the frontend (sign-in, sign-up, products, movements, labels, scan, alerts, categories, sites and settings) in Spanish and English. Still pending from v1: physical counts. Next, in this order: v0.2.0 visual design; a purchase list, Excel import and physical counts; security hardening; hierarchical locations (bins, racks and zones inside a site); assets with a maintenance record, tool loans and maintenance kits; roles per level, a daily board, budget per area and a manager's dashboard; a lightweight mobile PWA; then v2 (assisted recording), v3 (3D viewer and comments) and a phase 4 where Trazo fills in the organization's own formats. The first niche is maintenance areas. The full order is in the [roadmap](docs/specification.md#13-roadmap).

## License

Trazo is source-available under the [PolyForm Noncommercial License 1.0.0](LICENSE.md). You are free to read, study and use the code for any non-commercial purpose, such as learning, research or personal projects. Commercial use, including selling Trazo or offering it as a paid service, requires written permission from the author.

Copyright (c) 2026 Kevin Uribe
