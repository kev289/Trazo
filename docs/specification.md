# Trazo specification

A living document. It covers what Trazo is, what goes into each version, how the data is modeled and why each decision was made. It is updated every time something changes.

## Contents

1. [Problem](#1-problem)
2. [Who it is for](#2-who-it-is-for)
3. [What makes it different](#3-what-makes-it-different)
4. [Scope by version](#4-scope-by-version)
5. [Out of scope](#5-out-of-scope)
6. [Data model](#6-data-model)
7. [Domain rules](#7-domain-rules)
8. [Architecture](#8-architecture)
9. [API](#9-api)
10. [Ways to record](#10-ways-to-record)
11. [Search](#11-search)
12. [Labels](#12-labels)
13. [Roadmap](#13-roadmap)
14. [Decisions](#14-decisions)
15. [Open items and ideas](#15-open-items-and-ideas)

---

## 1. Problem

Many consumables inventories (paper, ink, soap, spare parts, fasteners, maintenance supplies) are kept in Excel or on paper. That leaves three questions without a clear answer:

- **What there is**: the real stock almost never matches the sheet.
- **Who used what**: there is no record of who took a product, when or what for.
- **What to buy**: purchases happen when something has already run out.

The underlying problem is not the lack of a tool but that **people do not record**. Recording a stock out takes time, the operator has their hands full or does not have the means at hand, and ends up not doing it.

## 2. Who it is for

- Administrative areas of medium and large companies (stationery, cleaning, cafeteria).
- Maintenance areas (spare parts, fasteners, consumable tools), often spread across several sites.
- Small businesses with supplies used every day (dental offices, barbershops, workshops).

Maintenance areas are the first niche: the first features after v1 come from how they work (see the [roadmap](#13-roadmap)).

Roles inside an organization:

| Role | Can |
|------|-----|
| `admin` | See and manage every site, the catalog, users and reports |
| `operator` | Record movements and check stock only at their own site |

Step 6 of the roadmap splits these into admin, supervisor and technician.

## 3. What makes it different

**Several ways to record the same stock out**, so there is no excuse not to:

1. **QR with the phone camera**: each product has a URL; scan it, enter the quantity and done.
2. **Fixed kiosk with a USB barcode scanner**: for places where phones are not allowed. The scanner works as a keyboard.
3. **Badge + product + quantity**: the operator identifies with their badge, scans the product and types the quantity.

All three end in the same call (`POST /movements`). The flow has to be doable **with only a scanner and a keyboard**, without a mouse or touch screen.

On top of that come **physical counts**: what is on the shelf is compared with what the system says and the differences are shown per site. That shows where recording is not happening.

Other points that set it apart from a spreadsheet:

- Search that tolerates typos and similar names.
- Attributes per product type (a screw is not the same as a ream of paper).
- Later: fill in the product by scanning the box and see the part in 3D with its measurements.
- The app in Spanish and English (i18n), for teams and customers in either language.

## 4. Scope by version

The three versions together make the full MVP. After them comes a phase 4 where Trazo fills in the organization's own formats (see the roadmap). The MVP is shown to customers, what they ask for is gathered and the next phases come from there. v1 can be shown informally as soon as it works, without waiting for the other two. The order in which everything ships, including the releases between these versions, is in the [roadmap](#13-roadmap).

### v1: inventory core (released in v0.1.0)

Everything below shipped in v0.1.0 except physical counts, which were not built yet and move to step 2 of the [roadmap](#13-roadmap).

- Organizations and sites.
- Users with a role and a site.
- Categories with an **attribute template** (schema in `jsonb`). Example: the *fasteners* category asks for diameter, length, thread type and head type.
- Products as the organization's **single catalog**.
- Stock levels per product and site, with a location (shelf, for example `C0706`).
- Movements: in, out, adjustment and transfer between sites.
- Recording by QR, kiosk and badge.
- Minimum stock alert.
- Fuzzy search with `pg_trgm`.
- Label generation and printing.
- Physical counts and a differences report.

### v2: assisted recording

- **Box scanning** to fill in the data of a new product:
  1. First the manufacturer's barcode (EAN), if it has one.
  2. Then free OCR (Tesseract or PaddleOCR) on the side of the box with the most information.
  3. Rule-based parsing of known texts, for example `M6 x 20 DIN 933` → diameter 6 mm, length 20 mm, standard DIN 933.
  4. A cheap vision model only as a fallback when the above is not enough.
  5. **The operator confirms** before saving. Nothing is saved on its own.
- **Search by photo**: take a photo of a part and look for similar products with image embeddings.
- **Damage reports**: anyone can report a damaged part: which product, at which site and location, a photo, who reports it and a status (reported, reviewed, closed). Each report creates a stock out movement of a new type `damage` in the same transaction, so the stock stays right without anyone subtracting it by hand. It also gives reports of how much is lost per site or area. It needs `damage` added to the `type` CHECK of `movements`.

### v3: 3D viewer

- A 3D view of the part in the browser (React Three Fiber).
- Labels anchored to points of the model that show the product's attributes: diameter, length, standard or reverse thread, head type.
- **The measurements do not come from the 3D scan.** They come from the attributes entered when the product is registered. The model is only the shape; at registration, each attribute is anchored to a point of the model.
- Path to get the model: 360° photo with a ruler → photogrammetry or Gaussian splatting.
- **Comments** attached to a damage report or a product (for example "I already ordered the spare part"), pushed live through the same WebSocket hub as the stock. Not a general chat: people already use WhatsApp or Teams for that, and a chat is a lot of work (read receipts, files, moderation) for little gain.

## 5. Out of scope

- **WMS**: picking, packing, dispatch routes and outbound orders to customers. Trazo is an IMS: it says what there is, where, and who moved it.
- Full WMS location logic (slotting, putaway rules, pick paths). Trazo only adds a location tree that says where each thing is: see [hierarchical locations](#hierarchical-locations).
- Accounting, purchase orders and issuing invoices. The purchase list in the roadmap is a list for whoever buys, not a purchase order. Trazo reads the supplier's electronic invoice to enter the goods and keep their cost, but it does not do the books.

## 6. Data model

```
organizations 1──* sites
organizations 1──* users *──1 sites
organizations 1──* categories 1──* products
products      1──* stock_levels *──1 sites
products      1──* movements *──1 sites
users         1──* movements
sites         1──* purchase_lists 1──* purchase_list_items *──1 products
sites         1──* counts 1──* count_lines *──1 products
sites         1──* purchase_invoices 1──* purchase_invoice_lines *──1 products
purchase_invoice_lines 0..1──1 movements (the entry of the line)
```

SQL draft (PostgreSQL). The current version is in `api/db/migrations/0002_base_tables.sql` and `0003_auth.sql`; if they differ, the migrations rule.

```sql
CREATE TABLE organizations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sites (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organizations(id),
    name       text NOT NULL,
    UNIQUE (org_id, name)
);

CREATE TABLE users (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organizations(id),
    site_id    uuid REFERENCES sites(id),           -- null for an admin of every site
    name       text NOT NULL,
    badge      text,                                -- badge code for the kiosk
    role       text NOT NULL CHECK (role IN ('admin', 'operator')),
    UNIQUE (org_id, badge)
);

CREATE TABLE categories (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id           uuid NOT NULL REFERENCES organizations(id),
    name             text NOT NULL,
    attribute_schema jsonb NOT NULL DEFAULT '[]'    -- fields the category asks for
);

CREATE TABLE products (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      uuid NOT NULL REFERENCES organizations(id),
    category_id uuid REFERENCES categories(id),
    sku         text NOT NULL,
    name        text NOT NULL,
    unit        text NOT NULL,                      -- unit, box, liter, meter...
    attributes  jsonb NOT NULL DEFAULT '{}',        -- values that follow the category's schema
    min_stock   numeric NOT NULL DEFAULT 0,
    supplier    text,
    barcode     text,                               -- manufacturer's EAN if there is one
    UNIQUE (org_id, sku)
);

CREATE TABLE stock_levels (
    product_id uuid NOT NULL REFERENCES products(id),
    site_id    uuid NOT NULL REFERENCES sites(id),
    quantity   numeric NOT NULL DEFAULT 0,
    location   text,                                -- e.g. C0706
    min_quantity numeric,                           -- this site's minimum; NULL = the product's min_stock
    PRIMARY KEY (product_id, site_id)
);

CREATE TABLE stock_alerts (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id),
    product_id      uuid NOT NULL REFERENCES products(id),
    site_id         uuid NOT NULL REFERENCES sites(id),
    quantity        numeric NOT NULL,               -- stock when last checked
    min_quantity    numeric NOT NULL,               -- minimum that applied when last checked
    opened_at       timestamptz NOT NULL DEFAULT now(),
    acknowledged_at timestamptz,                    -- someone saw it; it stays active
    acknowledged_by uuid REFERENCES users(id),
    resolved_at     timestamptz                     -- the stock went back above the minimum
);
-- one active alert per product + site
CREATE UNIQUE INDEX stock_alerts_one_active ON stock_alerts (product_id, site_id) WHERE resolved_at IS NULL;

CREATE TABLE movements (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id),
    product_id      uuid NOT NULL REFERENCES products(id),
    site_id         uuid NOT NULL REFERENCES sites(id),
    user_id         uuid NOT NULL REFERENCES users(id),
    type            text NOT NULL CHECK (type IN ('in', 'out', 'adjustment', 'transfer')),
    quantity        numeric NOT NULL,               -- positive comes in, negative goes out
    note            text,
    transfer_id     uuid,                           -- groups the out and the in of a transfer
    idempotency_key text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, idempotency_key)
);

CREATE INDEX products_name_trgm ON products USING gin (name gin_trgm_ops);
CREATE INDEX products_sku_trgm  ON products USING gin (sku gin_trgm_ops);
```

Example of `categories.attribute_schema` and `products.attributes`:

```jsonc
// schema of the "Fasteners" category
[
  { "key": "diameter_mm", "label": "Diameter", "type": "number", "required": true },
  { "key": "length_mm",   "label": "Length",   "type": "number", "required": true },
  { "key": "thread",      "label": "Thread",   "type": "option", "options": ["standard", "reverse"] },
  { "key": "head",        "label": "Head",     "type": "option", "options": ["hex", "allen", "phillips", "flat"] }
]

// attributes of a product in that category
{ "diameter_mm": 3, "length_mm": 20, "thread": "reverse", "head": "allen" }
```

The `label` of each field is data that the organization writes (in its own language), so the app shows it as it is and does not translate it.

Rules of a template (`api/internal/categories/schema.go`):

- `key`: lowercase letters, digits and `_`, starting with a letter, 40 characters at most, unique in the template. The app builds it from the label ("Diámetro de rosca" → `diametro_de_rosca`) and it cannot change once saved, because products store their values under it.
- `type`: `number`, `text` or `option`. `unit` (mm, kg…) only goes with `number`; `options` only with `option`, and an `option` field needs at least one.
- At most 40 fields per template and 100 options per field.
- **A new template must fit the products that already use the category.** Before saving, every one of those products is checked against it in the same transaction. If any would break (a new required field it does not have, a removed option it uses, a removed field it has a value for), the change is refused with `409 schema_breaks_products`, which says how many products fail and why.
- A product without a category cannot carry attributes (`attributes_without_category`).

Site rules (`api/internal/sites`): a site is deactivated, never deleted. It can only be deactivated when it is not the last active one, has no active users and has no stock left. Movements, transfers and new users at an inactive site are refused (`409 site_inactive`); a retry of a movement recorded before the site was closed still gets its original answer.

## 7. Domain rules

- **Movements are the source of truth.** `stock_levels` is a summary. Its quantity only changes inside the same transaction that inserts the movement; no endpoint edits it directly. The per-site minimum (`min_quantity`) is a setting, and an admin edits it.
- **Minimum stock alerts**: a product is low at a site when the site is active, the minimum that applies is above 0 and the stock is at or below it. The minimum that applies is the site's (`stock_levels.min_quantity`) or else the product's (`min_stock`). There is at most one active alert per product + site. It resolves itself when the stock goes back above the minimum; people only acknowledge it. A new drop opens a new alert.
- **A transfer** between sites = an out at the origin site + an in at the destination site, in a single transaction and with the same `transfer_id`. Both rows have `type = transfer`; the sign of the quantity says which one goes out (negative) and which one comes in (positive). An "in transit" status can be added later.
- **Idempotency**: each movement carries a unique key generated by the client. If the network fails and the client retries, the database rejects the duplicate and the stock is not subtracted twice. The retry gets the original movement back (`200`, `"replayed": true`). The same key with different data is a client bug and gets `409 idempotency_key_reused`. A transfer stores its two rows as `<key>:out` and `<key>:in`; client keys cannot contain `:`, so they never collide.
- **Per-site permissions**: an operator only records and checks at their site. The admin sees all of them. In a transfer, an operator can only send from their own site.
- **Adjustments**: only an admin records them, and they always carry a note that says why.
- **Concurrency**: the stock is changed with a single `UPDATE ... SET quantity = quantity + delta`, which locks the row until the transaction ends, so two movements at the same time never both read the old quantity. A transfer locks its two rows in a fixed order (lowest site id first), so two opposite transfers cannot deadlock.
- **Negative stock**: a stock out larger than the stock is rejected (`409 insufficient_stock`, with the available quantity) and nothing is saved. The `CHECK (quantity >= 0)` on `stock_levels` enforces it in the database. If the shelf really has less than the system says, an admin records an adjustment with a note (decision open to review).
- **Physical count**: the counted quantity is stored; the difference against the system is recorded as an `adjustment` movement, so the history always explains the current stock.

## 8. Architecture

```
trazo/
├── api/   Go: modular monolith
└── web/   React + Vite: PWA
```

### Backend (api/)

- Go with `net/http` from the standard library. If routing grows, move to `chi`.
- **Modular monolith**: each module (`products`, `movements`, `sites`, `auth`, `users`, `alerts`) lives in its own package with three layers:

```
handler.go   HTTP: reads the request, validates and responds with JSON
service.go   business rules and transactions
repo.go      data access with the code generated by sqlc
```

- Types are `structs` inside each module's package. There is no global types folder.
- PostgreSQL with `sqlc` (hand-written SQL → typed Go code) and versioned migrations in `db/migrations`.
- Docker Compose for the database in development (image `pgvector/pgvector`, which brings `pgvector`; `pg_trgm` comes in contrib).
- **Alerts worker** (`internal/alerts`): triggers send `pg_notify('stock_changed', …)` when the stock, a minimum or a site's status changes; a listener with `LISTEN` hands each notification to a worker goroutine, which checks that product + site (locking its stock row, so parallel checks never duplicate an alert). A sweep at startup and every 5 minutes (`time.Ticker`) catches anything a notification missed. Each change goes to an `alerts.Notifier`; in the server it pushes `alert.opened` / `alert.updated` / `alert.resolved` through the WebSocket hub to the screens of that site and to admins.
- **Real-time notices**: a WebSocket hub (goroutines and channels, one group of connections per `org_id`). When a movement is confirmed, the hub notifies that organization's clients. Library: `coder/websocket` or `gorilla/websocket`.
- **Errors with fixed codes**: every error response is `{"code", "message", "details"}`. `code` and the values of `details` are codes (`duplicate_sku`, `required`) that the frontend translates; `message` is English for developers.

### Frontend (web/)

- React + Vite + TanStack Query.
- **i18n with react-i18next**: every text on screen comes from `web/src/i18n/locales/` (Spanish by default, and English). The person picks the language on the sign-in screen or in Settings, and it is saved in the browser.
- **Installable PWA** with camera access to read QR codes. It also works on industrial terminals with a browser.
- When a WebSocket notice arrives, the frontend invalidates the TanStack Query cache of the affected product or list and asks for the data again.
- Offline mode (a queue of movements that syncs later) is left for a later phase. The idempotency key already prepares the ground.

### Services outside the monolith (future)

- **minivec**: our own vector database in Go (separate repository), used by Trazo as a search microservice via gRPC.
- **OCR**: second candidate to become its own service, because it is heavy and optional.
- **Embeddings**: with a free local model (for example `multilingual-e5-small` with Ollama) instead of a paid API. Vectors are stored in `pgvector` inside the same Postgres while minivec is not ready.

## 9. API

REST with JSON. Draft of the v1 routes:

| Method | Route | Use |
|--------|-------|-----|
| `GET` | `/health` | Server status |
| `POST` | `/auth/signup` | Create a company, its first site and admin (leaves the session started); only with `TRAZO_SIGNUP_ENABLED=true`, otherwise 403 `signup_closed` |
| `GET` | `/auth/config` | What the sign-in screens need before a session (`signup_enabled`) |
| `POST` | `/invitations` | Invite an email as admin or as operator of a site (admin); the answer carries the link, once. `GET /invitations` lists the pending ones, `DELETE /invitations/{id}` cancels one |
| `POST` | `/console/auth/login` | Sign in to the platform console (platform admins, own cookie). `GET /console/orgs`, `POST /console/orgs` (company + first site + admin invitation), `GET /console/orgs/{id}`, `POST /console/orgs/{id}/suspend` and `/reactivate`, `PUT /console/orgs/{id}/plan`, `POST /console/orgs/{id}/admins`, `GET /console/events` |
| `GET` | `/organization/support` | Until when the company allows Trazo's support (admin); `PUT` with `days` (0 to 30) gives or takes it back |
| `GET` | `/auth/invitations/{token}` | What an invitation link is for (public); `POST /auth/invitations/{token}/accept` with name and password creates the user and opens the session |
| `POST` | `/auth/login` | Sign in |
| `POST` | `/auth/logout` | Sign out |
| `GET` | `/me` | User, organization and site of the session |
| `POST` | `/me/password` | Change the password with the current one; closes the user's other sessions |
| `POST` | `/auth/logout-all` | Sign out on every device |
| `GET` | `/security/events` | The organization's sign-in log (admin) |
| `GET` | `/users` | Users of the organization (admin) |
| `POST` | `/users` | Create a user with a role and site (admin) |
| `POST` | `/users/{id}/deactivate` | Deactivate a user and end their sessions (admin) |
| `POST` | `/auth/badge` | Identification by badge at the kiosk |
| `GET` | `/sites` | Active sites of the organization; `?include_inactive=true` adds the inactive ones (done) |
| `POST` | `/sites` | Add a site (admin, done) |
| `PUT` | `/sites/{id}` | Rename a site (admin, done) |
| `POST` | `/sites/{id}/deactivate` | Deactivate a site: no users, no stock and not the last active one (admin, done) |
| `POST` | `/sites/{id}/activate` | Reactivate a site (admin, done) |
| `GET` | `/categories` | Categories with their templates and how many products use each one (done) |
| `GET` | `/categories/{id}` | One category (done) |
| `POST` | `/categories` | Create a category with its template (admin, done) |
| `PUT` | `/categories/{id}` | Rename and change the template; refused if it breaks existing products (admin, done) |
| `DELETE` | `/categories/{id}` | Delete a category that no product uses (admin, done) |
| `GET` | `/products?q=&category_id=&site_id=&stock=` | List and search products, with each one's stock in scope (`site_id` or every active site), its state (`ok`, `low`, `out`) and its stock by site (done) |
| `GET` | `/products/{id}` | Detail with stock per site |
| `POST` | `/products` | Create a product (validates attributes against the schema) |
| `GET` | `/products/code/{code}` | Find by SKU, barcode or QR |
| `POST` | `/movements` | Record a stock in, stock out or adjustment (done) |
| `POST` | `/transfers` | Transfer between sites (done) |
| `GET` | `/movements?product_id=&site_id=&from=&to=` | History, newest first (done) |
| `POST` | `/counts` | Open a physical count (admin); `PUT /counts/{id}/lines/{line_id}` and `POST /counts/{id}/lines` record what was counted, `POST /counts/{id}/confirm` turns the differences into adjustments |
| `POST` | `/invoices` | Upload a supplier's electronic invoice, `.zip` or `.xml` (admin); `PUT /invoices/{id}/lines/{line_id}` sets a line's product and units, `POST /invoices/{id}/receive` enters it, `GET /invoices/{id}/file` downloads the original |
| `GET` | `/alerts?site_id=` | Active alerts (an operator only sees their site) with counts (done) |
| `POST` | `/alerts/{id}/acknowledge` | Mark an alert as seen (done) |
| `PUT` | `/products/{id}/sites/{site_id}/min-stock` | A site's own minimum, or `null` for the product's (admin, done) |
| `GET` | `/labels?products=&category_id=&site_id=&layout=&start=` | Labels PDF (done) |
| `GET` | `/ws` | Notices WebSocket |

Body of `POST /movements`:

```jsonc
{
  "product_id": "…",
  "site_id": "…",                // optional: the user's site
  "type": "out",                 // in | out | adjustment
  "quantity": 2,                 // in and out: how many, always positive; adjustment: signed
  "note": "bearing replacement", // required for an adjustment
  "idempotency_key": "a3f1c2e0-…"
}
```

The API stores the out as `-2` (the sign convention of the table). Answer: `201` with `{ "movement", "stock", "replayed": false }`, where `stock` is the quantity at that site after the movement; or `200` with `"replayed": true` for a retry.

Body of `POST /transfers`:

```jsonc
{
  "product_id": "…",
  "from_site_id": "…",           // optional: the user's site
  "to_site_id": "…",
  "quantity": 4,                 // always positive
  "note": "for the night shift",
  "idempotency_key": "b7d2…"
}
```

Answer: `{ "transfer_id", "out", "in", "from_stock", "to_stock", "replayed" }`.

gRPC is only used to talk to minivec, not for the web client.

## 10. Ways to record

| Way | Where it helps | How it works |
|-----|----------------|--------------|
| QR with a phone | Offices, small warehouses | The camera opens the product's URL; the form already has the product and the user's site |
| Kiosk with a USB scanner | Areas without phones | The scanner types the code like a keyboard; Enter moves to the quantity field; Enter saves |
| Badge + product + quantity | Shared kiosk | First the badge identifies the user, then product and quantity |

Requirements of the kiosk flow:

- Works with only a scanner and a number pad.
- Autofocused field, no clicks.
- Visible and audible confirmation on save.
- A badge session that ends by itself after a few seconds of inactivity.

## 11. Search

- **v1, `pg_trgm`**: tolerates typos and partial matches in name, SKU and references. "gualla 2020" finds "guaya 2020"; "202089" finds the reference that contains it.
- When a product is created, similar ones are searched to **avoid duplicates** before saving.
- **Later, hybrid search**: `pg_trgm` for text and references + embeddings (`pgvector`) for meaning ("masking tape" ≈ "paper tape"). The scores are combined.
- **v2**: search by photo with image embeddings.

## 12. Labels

- Trazo generates per product: **QR** (with the product's URL) + **Code 128** (SKU) + readable text, and the location when a site is printed.
- They are generated in Go with `boombuler/barcode` (QR and Code 128 in one library) and drawn as vectors in a PDF with `go-pdf/fpdf`, for letter-size sticker sheets: 10 per sheet (4" × 2") or 30 per sheet (2.63" × 1"). `start=` begins at a free slot of a sheet already used.
- The QR holds `<app>/q/<product id>`: a route that only redirects (to the movements form or the product's page, as chosen on the scan screen). It uses the id because a SKU can change, and its own route because printed labels last longer than the app's pages.
- The QR uses error correction level Q (about 25% of the code can be damaged), for dirty areas.
- A SKU outside ASCII (with ñ or accents) cannot be encoded in Code 128: that label goes with QR and text only.
- `GET /labels?products=` or `?category_id=` and/or `?site_id=`. At most 500 labels per request.
- Output formats are `Renderer`s (`api/internal/labels/render.go`); PDF is the only one for now.
- If the product already has a manufacturer's barcode, it is reused.
- Only new or damaged labels are reprinted.
- For dirty areas (maintenance), laminated labels.
- Later: ZPL output for label printers, as a second `Renderer` registered as `format=zpl`.

## 13. Roadmap

### Done in v0.1.0

The v1 core, released on 2026-12-31:

- [x] Initial migration (tables in section 6) and Docker Compose working.
- [x] `products` queries with sqlc.
- [x] Products end to end: create, list, search, detail (API + screen).
- [x] Movements with a transaction and idempotency.
- [x] Sites, users and per-site permissions.
- [x] Recording by QR and kiosk.
- [x] Minimum stock alerts and WebSocket.
- [x] Labels in PDF.
- [ ] Physical counts and a differences report (not built yet; moved to step 2 below).

### Next, in this order

Each step ships as the next minor version (v0.2.0, v0.3.0, …). v1.0.0 is the MVP deployed with a real customer.

The order comes from discovery conversations about how the maintenance and administrative areas of mid-size companies work today:

- The day starts by reading chat messages to find out what is pending, what is damaged and what has to be bought.
- Goods received are typed into a spreadsheet, and counting a whole warehouse can take an entire shift.
- Every spare part is critical: without a given oil or cable a machine stops.
- Machines need a maintenance record for audits.
- Managers need reports to decide what to buy and to plan the budget.

Maintenance is the first niche. Inside, the product stays generic, so the same features serve other areas and businesses later.

1. **v0.2.0, visual design.** A design system (tokens as CSS variables, base components) and the screens redesigned on it. The design direction comes from Kevin; the logic stays in hooks so the screens can change without touching it. The tokens, dark mode and home screen are done; still to do: a site selector, a side panel to record a movement, a full-screen kiosk mode and filters on Products (in progress on its own branch).
2. **Purchase list, Excel import and physical counts.**
   - **Purchase list** (done: `internal/purchases`, `/purchases` in the app, linked from Alerts). Built from the stock alerts: each product gets a target stock, and the list suggests what is needed to reach it. The list can be edited before it is used, is grouped by supplier (products already have a `supplier` field) and exports to Excel (`excelize`), CSV or a PDF ticket. When the goods arrive, marking the list as received creates the stock in movements automatically. It is a list for whoever buys, not a purchase order: no approvals, supplier prices or invoices (see [out of scope](#5-out-of-scope)). How it works today: each site has at most one open list; the target stock is `products.target_stock`, or twice the minimum when it is empty, and never below the minimum; the supplier is copied from the product and can be changed on the list; only admins use it; receiving asks how much of each item arrived (everything as listed by default) and records all the entries in one transaction, once.
   - **Excel import with an onboarding wizard** (done: `internal/sheets`, Settings → Import and export, with the exports of products and stock and of the movement history). Most customers start from a spreadsheet. The wizard takes the file, maps its columns to Trazo's fields (code, name, category, site, location, quantity, minimum, supplier), shows the rows that fail and creates the products with their opening stock as movements. How it works today: .xlsx or .csv up to 5 MB and 5,000 rows; Trazo suggests the mapping from the headings; a SKU repeated on several rows is one product with stock at several sites; an unknown category is created empty; a SKU or barcode that already exists fails its row (the import only creates, it never updates); the person can import the rows that pass and leave the failing ones; everything is written in one transaction. The products export uses the same columns, so a file can go out and come back.
   - **Physical counts, cyclic and full** (done: `internal/counts`, `/counts` in the app, linked from Movements). The item still pending from v1. A cyclic count covers part of a site (a rack or a category, for example) on a schedule; a full count covers the whole site. Trazo compares what was counted with what it has, shows the differences per site, and confirming the count creates the adjustment movements for the variance. How it works today: an admin opens a full count or a cycle count of a category, a location prefix (a shelf) or both; each site has at most one open count; admins and the site's operators type what they count, line by line or by scanning a code (a product that was not on the count is added); the difference is against the stock when that line was counted, so movements made while counting are kept; on confirming, the lines nobody counted can be taken as 0; the adjustments carry the count's note. Counts on a schedule are still to do.
   - **Supplier electronic invoices** (done: `internal/invoices`, `/invoices` in the app, linked from the purchase lists). In Colombia the supplier sends the DIAN electronic invoice as a `.zip` with an XML (UBL 2.1, usually an `AttachedDocument` with the `Invoice` inside). How it works today: an admin uploads the `.zip` or the `.xml` and picks the site where the goods enter; Trazo reads the number, the CUFE, the issue date, the supplier's and buyer's NIT, the totals, the VAT and every line (quantity, unit, price, VAT, the supplier's code and the barcode); each line is matched to a product by barcode, then by SKU, then by what was chosen for the same supplier code on an earlier invoice; the admin fixes the product and how many units entered (a box of 100 is 1 on the invoice and 100 in stock), leaves lines like freight without a product, and receives it: every line with a product becomes an `in` movement linked to its invoice line, all in one transaction, once; the cost and VAT per unit that entered are kept on the line; the same CUFE can be uploaded once per company; the original file is stored and can be downloaded. Still to do: credit notes, and paper invoices with OCR (v2).
3. **Security hardening.**
   - Rate limit per IP, with the counters stored in Postgres so it works with several copies of the API (the login limit moves there too). Done: `internal/platform/ratelimit`, fixed windows in `rate_limits`; 1,200 requests a minute per IP (a whole office can share one), failed logins 5 per email and 50 per IP every 15 minutes, 5 wrong current passwords per user every 15 minutes. Behind a reverse proxy, `TRAZO_TRUST_PROXY=true` reads the client from `X-Forwarded-For`.
   - CSRF protection on every request that changes data. Done with Go's `http.CrossOriginProtection` (`Sec-Fetch-Site`, or `Origin` against `Host`), trusting `TRAZO_APP_URL`.
   - Sessions with an idle timeout and renewal, revoked when the password changes, plus "sign out everywhere". Done: a session ends after 7 days without use and 30 days after the login; its expiry and the cookie move forward while it is used (at most once an hour). Settings → Security changes the password (the other sessions close) and signs out on every device.
   - Security headers: CSP, HSTS and `X-Frame-Options`. Done on the API (`internal/platform/middleware`). The web app's headers go in the web server that serves the build, at deploy time: `Content-Security-Policy: default-src 'self'; script-src 'self' 'sha256-kdcLs27+zTr1ZHzG8lilImz+a8toIwZaieBsPutHRnE='; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'` (the hash is the theme script in `web/index.html`: it changes if that script changes; inline styles are React's `style` props), plus `Strict-Transport-Security`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY` and `Referrer-Policy: same-origin`.
   - A sign-in audit log (who, when, from where, success or failure). Done: `auth_events`, shown to admins in Settings → Security; it also keeps password changes and "sign out everywhere".
   - **Access and roles.** Sign-up closed: `POST /auth/signup` only works with `TRAZO_SIGNUP_ENABLED=true` (on in `.env.example` for your machine, off in production). A company admin invites people by email from Settings → People: Trazo makes a link (shown once, valid 7 days, only its hash is stored) and the person picks their name and password; one pending invitation per email in all of Trazo; accepting is one transaction, so the link makes one user. Operators without email are still added with a badge for the kiosk. Sign-in stays email + password, with the email unique in all of Trazo. Trazo does not mail the link yet (that comes with the password reset by email).
   - **Platform console** (done: `internal/console`, `/console` in the app). The people who run Trazo are platform admins in their own table (`platform_admins`), created on the server with `cmd/console-admin`, with their own session (`trazo_console` cookie, SameSite=Strict, 12 hours without use, 7 days at most) and their own sign-in limits and log (`console_events`). It lists every company with its status, plan (pilot, monthly license, installed at the customer), active users and sites, last use, admins and pending invitations; it never reads products, stock or movements. It creates a company with its first site and an invitation for its admin in one transaction, invites another admin, suspends a company (its people are signed out, cannot sign in and its invitation links stop working; nothing is deleted) and reactivates it. Support access: only the company's admin allows it, for up to 30 days, from Settings → Security, and it is logged in the company's sign-in log; the console shows it. Looking inside a company with that permission is still to do.
   - Later: TOTP two-factor sign-in and password reset by email.
4. **Hierarchical locations.** The location tree described below.
5. **Assets, tool loans and maintenance kits.**
   - **Assets with a maintenance record.** Machines and other equipment are registered as assets, each with a minimal maintenance record built from a template the organization configures. The base information is typed in once; after that, Trazo fills in each intervention from the stock outs recorded against the asset, with a description, a status and the signature of the person responsible. The default template starts from public equipment record formats, not from any company's internal documents.
   - **Where it was used.** A stock out can say what it was used on. What that is depends on the organization and is configurable: a machine, an area or a service.
   - **Tool loans.** Tools are lent and returned instead of consumed: who has each one, since when, and what has not come back.
   - **Maintenance kits.** A kit is the list of parts a job needs, a bill of materials per job that usually comes from the machine's manual. Trazo shows whether the whole kit is in stock before the job, and one scan deducts every part of it.
6. **Roles, daily board, budget and the manager's dashboard.**
   - **Roles per level**: admin, supervisor and technician (today's `operator`), each with its own permissions.
   - **Daily board**: one screen with what is pending, what is damaged and what has to be bought, so the day no longer starts by reading chat messages.
   - **Cost and budget per area**: products get a unit cost, and the stock outs add up the spend of each area against a budget the manager sets.
   - **Manager's dashboard** with simple spend KPIs: spend per month, per area and per machine, the most consumed products and what is out of stock.
7. **Mobile.** A lightweight PWA for phones on mobile data: small pages and few requests. Later, an offline queue of movements that is sent when the signal comes back.
8. **v2, assisted recording** (section 4): box scanning, search by photo and damage reports.
9. **v3, 3D viewer and comments** (section 4).
10. **Phase 4, formats filled in by Trazo.** Many areas have to hand in fixed formats, such as audit sheets and maintenance records. The organization uploads its format once, an AI model proposes how its fields map to Trazo's data, and a person confirms the mapping. From then on Trazo fills in the format deterministically, without AI: it never invents a value, it marks the fields it has no data for, and the signature stays a person's. The model is called through an API only for the mapping.

Each step is split into small GitHub issues, with a clear definition of "done".

### Hierarchical locations

Today a location is a free text field on `stock_levels` (for example `C0706`). This step turns it into a tree, so Trazo knows exactly where each thing is inside a site. It is the basic idea of a WMS (where is each thing) without picking, waves or dispatch.

- **A tree with levels each organization sets.** Site → Zone → Rack → Level → Bin, for example Main site → Warehouse → Rack 02 → Level 1 → Bin 03. Not every organization uses every level: a barbershop may only need Site → Rack.
- **A generated full code.** Each node has a short code and Trazo builds the full path, for example `SP-BOD-E02-N1-C03`. The same code shows on the label, on screen and in reports.
- **Stock lives at the lowest location.** A stock level becomes product + location + quantity. The site comes from walking up the tree, so totals per site keep working. Existing `stock_levels` are migrated: each site gets a root node, and each distinct free text location becomes a node under it.
- **A relocation movement.** A new movement type `relocation` moves stock from one location to another inside the same site. It is neither an in nor an out, and it keeps the history complete.
- **A QR label per bin.** Bin labels come from the same labels generator. The operator scans the bin, then the product, and Trazo records exactly where it went.
- **A tree view.** The product screen shows "12 in SP > Warehouse > E02 > C03", and the tree can be browsed to see what each rack holds.

Data model sketch:

```sql
CREATE TABLE locations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organizations(id),
    site_id    uuid NOT NULL,                -- the root of the branch, kept for fast filters
    parent_id  uuid REFERENCES locations(id), -- NULL only for the site's root node
    type       text NOT NULL,                -- zone, rack, level, bin… from the org's level list
    code       text NOT NULL,                -- short code, e.g. E02
    path       text NOT NULL,                -- stored full path, e.g. SP-BOD-E02-N1-C03
    active     boolean NOT NULL DEFAULT true,
    UNIQUE (org_id, parent_id, code)
);
```

To decide when the step starts:

- `ltree` or a materialized path in plain `text` for `path`.
- Where the level list per organization lives (a table or a setting in `jsonb`).
- Whether stock may sit on any node or only on leaves.
- What happens to the stored paths when a node is renamed or moved.
- Whether `stock_levels` gets a `location_id` column or is replaced by a new table.

## 14. Decisions

| Decision | Why |
|----------|-----|
| Go + React in a monorepo | Slower than Next.js alone, but chosen to learn Go in depth and get better at React |
| Standard `net/http` first | Understand the low level before using a router; `chi` if needed |
| Modular monolith | A single deployment and simple transactions; the modules are ready to be split if that is ever needed |
| Movements as the source of truth | The stock can always be rebuilt and explained from the history |
| Stock levels per product + site | An organization with several sites needs to know what each one has; the catalog is a single one |
| Attributes in `jsonb` with a schema per category | Each product type asks for different fields without a table per type |
| Idempotency key per movement | A retry because of a bad signal cannot subtract twice |
| Transfer as out + in in one transaction | Stock is never "lost" between sites |
| `pg_trgm` before embeddings | Solves typos and references with no cost and no extra services |
| Embeddings with a local model | Avoids paying an API for every search |
| REST + WebSockets | REST is simple for CRUD; WebSockets announces stock changes at once |
| Alerts woken by `LISTEN`/`NOTIFY` plus a periodic sweep | A trigger catches every change of the stock, whatever code made it, and is delivered only on commit; several copies of the API all hear it. The sweep covers notifications lost while the API was down |
| A minimum per site with the product's as the default | Sites of different size need different minimums, but most products only need one number |
| Alerts resolve themselves; people only acknowledge | Closing an alert by hand while the stock is still low would hide the problem |
| gRPC only toward minivec | Communication between our own services; the browser keeps using REST |
| PWA instead of a native app | A single codebase; it works on phones, tablets and industrial terminals |
| QR with a URL, no Bluetooth | The camera opens the URL directly; Bluetooth does not work in every browser |
| Three ways to record | The differentiator: recording has to be easier than not doing it |
| Measurements from the attributes, not from the 3D | A scan's measurements are not reliable; the entered ones are |
| The operator confirms what the OCR reads | OCR makes mistakes; bad data in an inventory is expensive |
| IMS, not WMS | Keep the scope focused on consumables traceability |
| Locations as a tree, without WMS logic | Plants and small warehouses need to know which bin holds what; slotting and pick paths are a different product |
| Migrations with `goose` | A single file per migration with its Up and its Down; sqlc reads it directly and it runs with `go run` without installing anything |
| Composite foreign keys with `org_id` | The database prevents mixing two organizations' data even if the code has a bug |
| Email unique across all of Trazo | The login is just email + password, without a "company code". A person at two companies uses two emails |
| Passwords with bcrypt (cost 12) | A slow hash with the salt inside; the database never holds the password |
| Server-side sessions, not JWT | Logout and deactivating a user cut access at once. The database only holds the SHA-256 hash of the token |
| HttpOnly, Secure, SameSite=Lax cookie | JavaScript cannot read the token and other sites cannot send a POST with the session |
| Same error for an unknown email and a wrong password | Nobody can find out which emails have an account |
| Limits in Postgres: 5 failed logins per email and 50 per IP every 15 min, 1,200 requests a minute per IP | Slows down whoever tries passwords, one account or many; every copy of the API shares the counters and a restart does not reset them |
| Sessions end after 7 days without use, 30 days at most | A forgotten session closes by itself, and a kiosk in daily use does not ask to sign in every morning |
| `X-Org-ID` header only with `TRAZO_DEV_MODE=true` | Useful to develop without login and leaves no hole in production |
| Users are deactivated, not deleted | Their movements keep pointing to them and the history stays complete |
| Code, database, docs and commits in English | Anyone can read the repository; the product is aimed at more than one country |
| UI in Spanish and English with react-i18next | The first customers speak Spanish, but the app is ready for others. Adding a language is adding a file |
| The API answers errors with codes, not sentences | The same code serves every language; the frontend turns it into text in the user's language |
| Quantity positive in the API for in and out | The type already says the direction; a kiosk only needs the operator to type "2", and a client cannot send a type and a sign that disagree |
| Stock changed with `UPDATE quantity = quantity + delta` | One statement that locks the row: two movements at the same time wait for each other. A row is first created with 0 (`EnsureStockLevel`) because Postgres checks `CHECK (quantity >= 0)` on the row of an `INSERT … ON CONFLICT` before it looks for the conflict |
| Fixed lock order in transfers | Two opposite transfers of the same product cannot deadlock |
| A retry answers 200 with the original movement | The client treats a retry and a first try the same way; only a key reused for different data is an error |
| Dates of the history as RFC 3339 times | The browser turns the day the person picked into times in their own time zone; the server never guesses one |
| QR with `/q/<id>` and not the page's address | A printed label lasts years; `/q/` only redirects, so the pages can move without reprinting |
| Codes drawn as vectors in the PDF | Sharp on any printer, and a lighter file than pasting images |
| Camera with the standard `BarcodeDetector` and the `barcode-detector` package as a fallback | The code follows the web standard; where the browser lacks it, the package gives the same API with ZXing in WebAssembly, served by the app itself (no CDN) |
| Vitest + React Testing Library for the frontend | Vitest reuses Vite's config; Testing Library tests what a person sees and types, which fits a form meant for a scanner and a keyboard |
| Natural order with an ICU collation (`natural_sort`) | "M6" sorts before "M10" for names that mix words and numbers, without a column or a function of our own |
| Search ranked in tiers (exact code, whole token, contains, similar) | Trigram similarity alone gave "M10" a score for "M6" and the old tie-break by name put it first; a whole token match ("M6" not followed by a digit) is what a person means |
| A template change is checked against the products that use it | Editing a template must never leave products with values the catalog no longer understands |
| Keys of saved template fields are fixed | Products store values under the key; renaming the label is enough for the people who read it |
| Sites deactivated with `FOR SHARE` / `FOR NO KEY UPDATE` locks | A movement and a deactivation at the same moment wait for each other, so a site is never closed with stock or a movement written to a closed site |
| Migrations rewritten in English instead of a rename migration | There was no production database yet, and a rename migration would have left the Spanish DDL in the history forever |

## 15. Open items and ideas

- Domain: `trazo.app` or `trazo.io` (to be checked).
- Pricing model: per site, per user or per number of products.
- Whether a supervisor has to approve adjustments (roles per level are step 6 of the roadmap).
- "In transit" status for transfers.
- Validation with real users before finishing v2.
- Decide whether negative stock is allowed or always blocked.
- Consumption reports per user and per period, beyond the manager's dashboard of step 6.
- Purchase suggestions based on average consumption, on top of the purchase list's target stock.
