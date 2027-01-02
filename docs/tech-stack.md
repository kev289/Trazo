# Tech stack map

Every library and tool Trazo uses, what it is, why it is here and **where in the repository it is used**. Update this file whenever a dependency is added, removed or starts being used somewhere new.

Versions are the ones pinned in `api/go.mod` and `web/package.json`.

## Backend (`api/`)

### Go standard library

| Package | What it is | Why Trazo uses it | Where |
|---------|------------|-------------------|-------|
| `net/http` | HTTP server and router (`ServeMux` with methods and `{id}` wildcards since Go 1.22) | Learn the low level before adding a router; it is enough for the routes so far | `cmd/server/main.go` (two muxes: public and protected), every `internal/*/handler.go`, `internal/auth/middleware.go` |
| `net/http/httptest` | A real HTTP server for tests | Integration tests call the routes end to end; some unit tests call a handler with a fake store | Integration: `tests/integration/testutil/testutil.go` (`ServeAs`, a test server that plays the auth middleware) and every package under `tests/integration/`. Unit: `internal/labels/handler_test.go` |
| `bytes`, `io` | Buffers and writers | The labels PDF is built in memory before answering, so a failure can still be a JSON error | `internal/labels/handler.go`, `internal/labels/render.go` (`Renderer.Render` writes to an `io.Writer`) |
| `encoding/json` | JSON encoding and decoding | Request and response bodies | `internal/platform/httpjson/httpjson.go` (shared `Write`, `WriteError`, `Decode`), `internal/products/schema.go` |
| `context`, `os/signal` | Cancellation and graceful shutdown | The server stops cleanly on Ctrl+C or SIGTERM, and the same `ctx` stops the alerts worker and its listener | `cmd/server/main.go`, `internal/alerts/worker.go` (`Run` returns when `ctx` is canceled), `internal/alerts/listener.go` (`WaitForNotification(ctx)` wakes up on cancel) |
| `time` (`Ticker`, `After`) | Timers | The alerts worker sweeps every 5 minutes (`time.Ticker`), gathers notifications for 100 ms before checking them (`time.After`, a debounce) and waits longer and longer to reconnect the listener (1 s up to 30 s) | `internal/alerts/worker.go`, `internal/alerts/listener.go` |
| `encoding/csv` | CSV writer | The purchase list as CSV, with a UTF-8 BOM so Excel opens the accents, and values that start with `=`, `+`, `-` or `@` escaped so a spreadsheet never runs them as a formula | `internal/purchases/export.go` |
| `regexp` | Regular expressions | Checks the key of a template field (`^[a-z][a-z0-9_]{0,39}$`) | `internal/categories/schema.go` |
| `slices` | Helpers for slices | Options of a template, sorting the sites a movement locks | `internal/categories/schema.go`, `internal/movements/repo.go` |
| `sync` | Mutexes, `Once`, `WaitGroup` | The login rate limiter and the password helpers; `main` waits for the background goroutines before closing the pool (`WaitGroup.Go`, Go 1.25); the concurrency tests launch many requests at once | `internal/auth/limiter.go`, `internal/auth/password.go`, `cmd/server/main.go` (alerts worker and listener), `tests/integration/alerts/concurrency_test.go`, `tests/integration/alerts/listener_test.go`, `tests/integration/movements/idempotency_test.go`, `tests/integration/movements/concurrency_test.go`, `tests/integration/sites/deactivation_test.go` |
| `testing` | Go's test runner (`go test`) | Unit and integration tests | Unit tests next to their code (`internal/*/*_test.go`); integration tests in `tests/integration/` (see "Where the tests live" below) |

### Go modules

| Module | What it is | Why Trazo uses it | Where |
|--------|------------|-------------------|-------|
| `github.com/jackc/pgx/v5` | PostgreSQL driver | The fastest Go driver for Postgres; sqlc generates code for it | **`pgxpool`** (connection pool): `internal/platform/db/db.go` (`Connect`, `InTx`), `internal/users/repo.go`, `internal/auth/repo.go`, `internal/movements/repo.go`, `internal/categories/repo.go`, `internal/sites/repo.go`. **`pgx.Tx`** (transactions): `internal/platform/db/db.go`, `internal/movements/repo.go` (movement + stock, with the site locked), `internal/users/repo.go` (create with the site locked, deactivate), `internal/categories/repo.go` (template change checked against its products), `internal/sites/repo.go` (deactivate), `internal/alerts/repo.go` (each alert check: lock the stock row, then open, refresh or resolve), `internal/purchases/repo.go` (create a list with its suggested items; receive it: lock the list, record every entry with `movements.RecordInTx` and close it). `internal/movements/intx.go` (`RecordInTx`: movements written inside another module's transaction). **`LISTEN` + `Conn.WaitForNotification`** (Postgres notifications) and **`pgxpool.Conn.Hijack`** (takes the listening connection out of the pool for good): `internal/alerts/listener.go`. **`pgconn.PgError`** (reading Postgres error codes and constraint names): `internal/products/repo.go`, `internal/auth/repo.go`, `internal/movements/repo.go` |
| `github.com/google/uuid` | UUID type and generator | Every id is a UUID; sqlc maps Postgres `uuid` to it (see `sqlc.yaml`) | Across all modules; `internal/movements/repo.go` creates the `transfer_id` |
| `golang.org/x/crypto` (`bcrypt`) | Password hashing | A slow hash with the salt inside, so the database never holds passwords | `internal/auth/password.go` |
| `github.com/boombuler/barcode` (v1.2) | Encoders for QR (`barcode/qr`) and Code 128 (`barcode/code128`) | One library for both codes of a label, pure Go, still released (v1.2.0 in December 2026). It was chosen over `skip2/go-qrcode`, which only does QR and has had no release since 2020 | `internal/labels/codes.go` (`QRMatrix` with error correction Q, `Code128Matrix`). The renderer reads each code as a grid of modules and draws it as vector rectangles |
| `github.com/go-pdf/fpdf` (v0.9) | PDF writer | Pure Go, no font files needed: its built-in Helvetica and Courier cover Spanish through the Windows-1252 translator. It has had no new release since 2023 but is stable; it sits behind the `Renderer` interface, so switching it touches one file | `internal/labels/pdf.go` (pages, text, the rectangles of the codes), `internal/purchases/export.go` (the purchase list as an 80 mm ticket, as long as the list) |
| `github.com/coder/websocket` (v1.8.15) | WebSocket server (and client, for the tests) | Small, maintained, context-based API that fits `net/http` (`Accept` takes the normal `ResponseWriter`), checks the browser's `Origin` for us and answers pings and close frames by itself. Chosen over `gorilla/websocket`, which works but needs more hand-written code for the same thing (a read loop for pongs, a mutex for concurrent writes). Pinned to v1.8.15 because v1.8.16 and later require Go 1.26, and the module stays on Go 1.25 | `internal/realtime/handler.go` (`Accept` with `OriginPatterns`, `CloseRead`, `Ping`, `Write`, close codes). Tests: `tests/integration/realtime/` (`Dial`, `CloseStatus`) |
| `github.com/xuri/excelize/v2` (v2.11.0) | Reads and writes Excel files (`.xlsx`) in pure Go | The purchase list exports to Excel, and the import wizard of roadmap step 2 will read spreadsheets with it. Pinned to v2.11.0 because v2.11.1 and later require Go 1.26, and the module stays on Go 1.25 | `internal/purchases/export.go` (`NewFile`, `SetSheetRow`, styles, `AutoFilter`, frozen header with `SetPanes`). Tests read the file back with `OpenReader`: `internal/purchases/export_test.go` |

### Tools (not imported by the code)

| Tool | What it is | Why Trazo uses it | Where |
|------|------------|-------------------|-------|
| **sqlc** (v1.32) | Turns hand-written SQL into typed Go code | SQL stays visible and reviewable, and a typo in a column fails at generate time instead of in production | Config: `api/sqlc.yaml` (type overrides: `uuid` → `uuid.UUID`, `numeric` → `float64`, `timestamptz` → `time.Time`, nullable ones as pointers, so a nullable `numeric` such as `stock_levels.min_quantity` is `*float64`). Input: `api/db/queries/*.sql` (`auth`, `users`, `products`, `categories`, `sites`, `movements`, `labels`, `alerts`, `purchases`). Output (never edited by hand): `api/internal/platform/db/sqlcdb/`. Run `sqlc generate` in `api/` after changing a query or a migration |
| **goose** (v3.30.2) | Database migrations | One file per migration with its Up and its Down; runs with `go run`, nothing to install | `api/db/migrations/0001` … `0007`. A migration with a `$$` function body wraps it in `-- +goose StatementBegin` / `StatementEnd` (`0006_stock_alerts.sql`). Command in the README |
| **Docker Compose** | Runs the local database | Same Postgres for everyone in one command | `docker-compose.yml` |
| **PostgreSQL 17** (`pgvector/pgvector:pg17` image) | The database | Transactions, constraints that protect the data, `pg_trgm` for fuzzy search and `pgvector` for later | `pg_trgm`: `db/migrations/0001_extensions.sql` and the search in `db/queries/products.sql`. **ICU collation `natural_sort`** (numbers inside text sort as numbers, "M6" before "M10"): created in `db/migrations/0005_categories_sites.sql`, used in `ORDER BY ... COLLATE natural_sort` in `db/queries/products.sql`, `categories.sql` and `sites.sql`. **Row locks** (`FOR UPDATE`, `FOR SHARE`, `FOR NO KEY UPDATE`): `db/queries/categories.sql` (`LockCategory`), `db/queries/sites.sql` (`LockSite`, `LockSiteForChange`) and `db/queries/alerts.sql` (`LockStockForAlert`, `FOR NO KEY UPDATE OF sl`). **Triggers + `pg_notify`** (a notification on the channel `stock_changed` when the stock, a minimum or a site's `active` changes; Postgres delivers it only if the transaction commits): `db/migrations/0006_stock_alerts.sql`, listened to in `internal/alerts/listener.go`. **Partial unique index** (`stock_alerts_one_active`: one active alert per product + site; `purchase_lists_one_open` in `0007_purchase_lists.sql`: one open purchase list per site) and an **SQL function** with the rule of a low stock (`stock_below_minimum`, used by `LockStockForAlert` and `SweepCandidates`): `0006_stock_alerts.sql`. `pgvector`: enabled, not used yet |

## Frontend (`web/`)

### Runtime libraries

| Library | What it is | Why Trazo uses it | Where |
|---------|------------|-------------------|-------|
| **React** 19 | UI library | Components and hooks | Everything under `web/src/`. **`useReducer`** (state with named actions, for the template editor): `features/categories/template.ts` (`useTemplateEditor`) |
| **TanStack Query** 5 | Server state: fetching, cache, loading and error states, refetching | Data that lives in the API is never copied into local state; screens ask the cache and it keeps them fresh | Client and global error handling: `src/main.tsx` (`QueryClient`, `QueryCache`, `MutationCache`). **`useQuery`**: `features/auth/api.ts` (`useSession`), `features/products/api.ts` (`useProducts`, `useProduct`), `features/sites/api.ts` (`useSites` for active sites, `useAllSites` for Settings), `features/categories/api.ts` (`useCategories`, `useCategory`), `features/movements/api.ts` (`useHistory`), `features/purchases/api.ts` (`usePurchaseLists`, `usePurchaseList`), `features/alerts/api.ts` (`useAlerts`, refreshed by `alert.*` live events and polled every 2 minutes with **`refetchInterval`** as a fallback; the alerts page and the badge in `components/layout/Dock.tsx` share its cache, so one request serves both). **`useMutation`**: `features/auth/api.ts` (login, signup, logout), `features/products/api.ts` (create, update; `useSetSiteMinStock` writes the answer straight into the product's cache with **`setQueryData`** and invalidates `['alerts']`), `features/alerts/api.ts` (`useAcknowledgeAlert`), `features/purchases/api.ts` (create, edit items, receive and cancel a purchase list; each answer is written into the list's cache with `setQueryData`, and receiving also invalidates `['products']`, `['movements']` and `['alerts']`), `features/categories/api.ts` (create, update, delete; they invalidate `['categories']` and `['products']`), `features/sites/api.ts` (create, rename, activate/deactivate; they invalidate `['sites']`), `features/movements/api.ts` (`useRecordMovement`, `useTransfer`, which invalidate `['movements']` and `['products']`). `features/labels/api.ts` (`useGenerateLabels`, which downloads the PDF). **`queryClient.fetchQuery`**: `features/scanner/hooks/useScanResolver.ts` (checks that a scanned product exists and leaves it in the cache for the next page). **`keepPreviousData`**: product list and movement history pagination |
| **React Router** 8 | Routing in the browser | Pages with their own URL, search and filters in the URL | Route map: `src/App.tsx`. `BrowserRouter`: `src/main.tsx`. `useParams`, `useSearchParams`, `useNavigate`, `Link`, `NavLink`: `features/products/pages/*Page.tsx`, `features/categories/pages/*Page.tsx`, `features/sites/pages/SitesPage.tsx`, `features/settings/pages/SettingsPage.tsx`, `features/movements/pages/MovementsPage.tsx` (`?product=`), `features/movements/components/MovementHistory.tsx`, `features/auth/*`, `components/layout/Dock.tsx`, `components/layout/Layout.tsx`. `/scan`, `/labels` and `/q/:id` (the link inside a label's QR, `features/scanner/pages/QrRedirect.tsx`) are in `src/App.tsx`. Tests use `MemoryRouter` in `tests/utils.tsx` |
| **barcode-detector** (v3) | The web standard `BarcodeDetector` for browsers that lack it, built on ZXing in WebAssembly | The camera code is written against the standard API: where the browser has it (Chrome on Android), it is used directly; elsewhere (Firefox, Safari on iPhone) this package gives the same API. Loaded only when the camera is turned on | `features/scanner/detector.ts` (`createDetector`, with a dynamic `import('barcode-detector/ponyfill')`, the version that does not touch `window`). Tests replace it with `vi.mock` in `tests/features/scanner/pages/ScannerPage.test.tsx` |
| **zxing-wasm** (3.1.9, pinned) | The ZXing reader compiled to WebAssembly; `barcode-detector` uses it inside | Listed on its own only to import its `.wasm` file with Vite's `?url`, so the app serves it itself instead of downloading it from a CDN (works offline and on closed networks). Pinned to the exact version that `barcode-detector` asks for, so there is a single copy | `features/scanner/detector.ts` (`zxing-wasm/reader/zxing_reader.wasm?url` passed to `prepareZXingModule`) |
| **Tailwind CSS** 4 (`tailwindcss`, `@tailwindcss/vite`) | Utility classes generated from the classes used in the code | Kevin knows it well, and v4 is configured in CSS: the design tokens stay as variables and `@theme` turns them into utilities, so the look still changes by editing variables. Tailwind's own palette is off, so only the tokens exist as colors | Tokens, `@theme` and base layer: `src/styles.css`. Plugin: `web/vite.config.ts`. Shared class recipes (buttons, fields, tables, notices, badges, chips) and `cx()`: `src/lib/ui.ts`. Every component uses utilities in `className`. See `docs/design-tokens.md` |
| **i18next** + **react-i18next** | Translations | The UI in Spanish (default) and English; the API sends error codes and the frontend turns them into text | Setup: `src/i18n/index.ts`. Texts: `src/i18n/locales/es.ts` and `en.ts` (typed, so a missing key fails the build). `useTranslation`: every page and component. Error codes to text: `src/lib/errors.ts` |

### Browser APIs (no library)

| API | What it is | Where |
|-----|------------|-------|
| `navigator.mediaDevices.getUserMedia` | The camera. Only on `https://` or `localhost` | `features/scanner/hooks/useCameraScanner.ts` |
| `BarcodeDetector` | Reads codes from the camera's video, where the browser has it | `features/scanner/detector.ts` |
| `URL.createObjectURL` | A temporary address for the labels PDF in memory, so a link can open it | `features/labels/hooks/useObjectUrl.ts` |
| `localStorage` | Remembers where to go after a scan (`trazo.scan.target`) | `features/scanner/scanTarget.ts` |
| `localStorage` + `storage` event | The current site of the site selector (`trazo.site`, `all` for every site), shared by every screen and by other tabs | `features/sites/currentSite.ts` (`useCurrentSite`, with `useSyncExternalStore`), `features/sites/components/SiteSelector.tsx` |
| Fullscreen API (`requestFullscreen`, `fullscreenchange`) | The kiosk in full screen, entered from a press (the browser needs a gesture) | `hooks/useFullscreen.ts`, `features/kiosk/pages/KioskPage.tsx`, the "Open kiosk" button in `features/home/pages/HomePage.tsx` |
| `localStorage` + `matchMedia('(prefers-color-scheme: dark)')` | Light or dark theme: follows the device until the person picks one with the toggle (`trazo.theme`), written as `data-theme` on `<html>` | `lib/theme.ts` (`useTheme`, with `useSyncExternalStore`), `components/layout/TopBar.tsx` (the toggle), the inline script in `web/index.html` (applies it before the first paint), the two dark blocks in `src/styles.css` (the utilities read the variables, so they need no `dark:` variant) |
| `WebSocket` | A connection that stays open, so the server can send events | `features/live/hooks/useLiveUpdates.ts` (live stock). Tests replace it with a fake class in `tests/features/live/hooks/useLiveUpdates.test.tsx` |

### Fonts

| Font | What it is | Why Trazo uses it | Where |
|------|------------|-------------------|-------|
| **Space Grotesk** (SIL Open Font License) | Geometric sans serif | The logo's typeface; used for titles and numbers so the brand carries into the app | Loaded from Google Fonts in `web/index.html`; `--font-display` in `@theme`, `src/styles.css` (`h1`, `h2`, `font-display` on quantities) |
| **Inter** (SIL Open Font License) | Sans serif made for screens | Clear at small sizes and on cheap tablets in a plant | Loaded from Google Fonts in `web/index.html`; `--font-sans` in `@theme`, `src/styles.css`. Without the network both fall back to the system font, so the app still works offline |

### Build and test tools

| Tool | What it is | Why Trazo uses it | Where |
|------|------------|-------------------|-------|
| **Vite** 7 | Dev server and bundler | Fast reloads; the `/api` proxy means the session cookie works without CORS | `web/vite.config.ts` (`server.proxy` and the `test` section), `web/index.html` |
| **@vitejs/plugin-react** | React support for Vite | JSX and fast refresh | `web/vite.config.ts` |
| **TypeScript** 5 | Typed JavaScript | Types for the API responses and the translations | `web/tsconfig.json`; `npm run build` runs `tsc --noEmit` first, so tests are type-checked too |
| **Vitest** 5 | Test runner built on Vite (same API as Jest: `describe`, `it`, `expect`, `vi`) | Reuses Vite's config, so tests understand the same imports and JSX | Config: `test` in `web/vite.config.ts`. Setup: `tests/setup.ts`. Helpers (fake API with `vi.stubGlobal('fetch')`, providers, test data): `tests/utils.tsx`. Tests live in `web/tests/`, in the same folders as the code in `web/src/`, as `*.test.ts(x)`. Run with `npm test` (or `npm run test:watch`) |
| **jsdom** | A browser simulated in Node | Components render without opening Chrome | `environment: 'jsdom'` in `web/vite.config.ts` |
| **React Testing Library** (`@testing-library/react`, `@testing-library/dom`) | Renders components and finds elements the way a person does (by label, role, text) | Tests check behavior, not implementation details | `render` in `tests/utils.tsx`; `screen`, `within`, `waitFor` in every `*.test.tsx` |
| **@testing-library/user-event** | Simulates real typing, clicks and keys | The movements form is meant for a scanner and a keyboard, so the tests type the code and press Enter | `tests/features/movements/components/*.test.tsx`, `tests/features/products/pages/ProductsPage.test.tsx` |
| **@testing-library/jest-dom** | Extra matchers: `toBeInTheDocument`, `toHaveValue`, `toHaveFocus`… | Readable assertions | Loaded once in `tests/setup.ts` |

## Live stock (WebSockets)

When a movement or a transfer is committed, every open screen of the same organization refreshes that product's stock and the history, without reloading.

```
POST /movements -> movements.Service -> (commit) -> realtime.Hub.Publish -> GET /ws sockets of that org -> useLiveUpdates -> TanStack Query refetch
```

| Piece | Where | What it does |
|-------|-------|--------------|
| `Broadcaster` interface, `Event` | `api/internal/realtime/event.go` | What a module needs to announce something. An event has an `OrgID`, a `Type` (`"stock.changed"`), optional `SiteIDs` (only those sites' users and the admins get it) and `Data`. Future events (stock alerts, v3 comments) use the same interface |
| `Hub` | `api/internal/realtime/hub.go` | In-process `Broadcaster`: connections grouped by organization in a `map` behind a `sync.RWMutex`, one buffered channel per connection. `Publish` never waits: a connection whose buffer is full is disconnected (it reconnects and refetches, which is better than silently missing one event). `Close` runs on server shutdown (`http.Server.RegisterOnShutdown`) |
| `GET /ws` | `api/internal/realtime/handler.go` | Needs a real session (the cookie, checked by the auth middleware) and an allowed `Origin` (the host of `TRAZO_APP_URL`), against cross-site WebSocket hijacking. Clears the server's read and write timeouts for that connection (`http.ResponseController`), pings every 25 s, closes after 30 min so the session is checked again on reconnect, and closes if the browser sends data (it only listens) |
| `stock.changed` | `api/internal/movements/events.go`, published from `service.go` | `{"product_id", "type", "levels": [{"site_id", "quantity"}]}`. Only after the commit, never for a replayed idempotency key or a failed movement. Goes to the whole organization, because `GET /products/{id}` already shows every site's stock to every role. The request's cancellation is ignored (`context.WithoutCancel`), so a person closing the page right after recording does not lose the event for everyone else |
| `alert.opened`, `alert.updated`, `alert.resolved` | `api/internal/alerts/realtime.go` (`NewBroadcastNotifier`, the worker's `Notifier` in `cmd/server/main.go`) | `{"alert_id", "product_id", "site_id", "quantity", "min_stock"}`, with `SiteIDs` set to the alert's site, so only that site's users and the admins get it (the same people `GET /alerts` shows it to). Sent by the worker after the alert is saved. With several API copies every worker hears the `NOTIFY`, but only the one that changes the alert publishes it, to its own hub: the same cross-copy step below covers it |
| `useLiveUpdates`, `LiveStatus` | `web/src/features/live/` | One socket for the signed-in app (mounted in `components/layout/Layout.tsx`). Groups the events of 300 ms and invalidates `['products','detail',id]` and `['movements']` (and `['alerts']` for an `alert.*` event); it does not write the event's numbers into the cache, because two movements can arrive out of order and a refetch always ends with what the database has. Reconnects with exponential backoff and jitter (1 s to 30 s), at once on the browser's `online` event, and after a reconnect invalidates `['products']`, `['movements']` and `['alerts']` to catch what was missed. `LiveStatus` is a plain "Live / Reconnecting…" sign |
| Vite proxy | `web/vite.config.ts` (`ws: true`) | Forwards `/api/ws` to the API in development, so the cookie goes with it |

### Realtime across several API copies (next step)

The `Hub` only knows the sockets connected to its own process. With two or more copies of the API (Kubernetes replicas), a movement recorded on copy A would not reach the screens connected to copy B. The plan, without changing the modules that publish:

1. A `PostgresBroadcaster` that implements `Broadcaster` with `NOTIFY trazo_events, '<json>'` (payloads stay small, under Postgres' 8000-byte limit).
2. Each copy keeps one connection doing `LISTEN trazo_events` (`pgx.Conn.WaitForNotification`) and hands what arrives to its local `Hub.Publish`.
3. Bonus: a `NOTIFY` sent inside the movement's transaction is delivered only if it commits, so "never before commit" would be guaranteed by Postgres itself.

Redis Pub/Sub is the alternative if Trazo ever needs more than one database or a lot more traffic; for now Postgres avoids running another service.

## Where the tests live

| Kind | Where | Runs with | Needs |
|------|-------|-----------|-------|
| Go unit tests | Next to the code they test, in the same package: `internal/<module>/*_test.go` (for example `service_test.go` next to `service.go`). This is the Go convention, and it lets them reach the package's internals | `go test ./internal/...` | Nothing |
| Go integration tests | `api/tests/integration/<module>/`, one package per module (`alerts`, `auth`, `categories`, `labels`, `movements`, `products`, `purchases`, `realtime`, `sites`), split by topic (for example `movements/idempotency_test.go`, `concurrency_test.go`, `transfers_test.go`). They test from outside, through the HTTP routes and the exported API of each module. Shared setup (database, clean-up, test server, JSON requests) is in `tests/integration/testutil/` | `go test ./tests/integration/...` | Postgres with the migrations applied and `TRAZO_TEST_DATABASE_URL`; without it they are skipped |
| Vitest component and unit tests | `web/tests/`, in the same folders as the code in `web/src/`, as `*.test.ts(x)`; setup and fake API in `tests/setup.ts` and `tests/utils.tsx` | `npm test` in `web/` | Nothing (fake API) |
| End-to-end tests (browser) | `web/e2e/` when they are added (Playwright is not installed yet) | — | — |

### Not used (on purpose)

- **Zustand** or another global store: there is no client-only state shared by many screens yet. Server data belongs to TanStack Query. It may come with the offline queue of movements.
