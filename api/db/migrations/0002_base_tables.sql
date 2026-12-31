-- Trazo base tables (v1): organizations, sites, users, categories, products,
-- stock_levels and movements.
--
-- Ideas that repeat across the whole file:
--
-- 1. Multi-tenant: almost every table has org_id. One database serves several
--    organizations, and every query filters by its org_id.
--
-- 2. Composite foreign keys (org_id, id): when a table points to another one
--    in the same organization (for example, a product to its category), the
--    foreign key includes org_id. That way the database does not let a
--    product from company A point to a category from company B, even if the
--    code has a bug. For this, every "parent" table declares UNIQUE (org_id, id).
--
-- 3. Nothing is deleted in cascade. Movements are the inventory history;
--    deleting a product or a site must not take that history with it. If
--    someone tries, Postgres rejects it.

-- +goose Up

-- A company or business that uses Trazo.
CREATE TABLE organizations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Each physical place of an organization where inventory is kept.
CREATE TABLE sites (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organizations (id),
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, name),  -- no two sites with the same name in one organization
    UNIQUE (org_id, id)     -- used by the composite foreign keys (idea 2)
);

-- People who use Trazo. Sign-in data (email, password) is added in another
-- migration, together with the auth module.
CREATE TABLE users (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organizations (id),
    site_id    uuid,                 -- null only for an admin of every site
    name       text NOT NULL,
    badge      text,                 -- badge code for the kiosk
    role       text NOT NULL CHECK (role IN ('admin', 'operator')),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id),
    UNIQUE (org_id, badge),          -- a badge identifies exactly one person
    UNIQUE (org_id, id),
    -- An operator always works at a site; only an admin may have none.
    CONSTRAINT users_operator_has_site CHECK (role = 'admin' OR site_id IS NOT NULL)
);

-- Product types. "attribute_schema" says which attributes each type asks
-- for; for example, fasteners ask for diameter, length, thread and head (see
-- docs/specification.md).
CREATE TABLE categories (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id           uuid NOT NULL REFERENCES organizations (id),
    name             text NOT NULL,
    attribute_schema jsonb NOT NULL DEFAULT '[]',
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, name),
    UNIQUE (org_id, id),
    -- The schema is a list of fields, so it has to be a JSON array.
    CONSTRAINT categories_schema_is_array CHECK (jsonb_typeof(attribute_schema) = 'array')
);

-- The organization's single product catalog. A product exists once even if it
-- is at several sites; how much there is at each site goes in stock_levels.
CREATE TABLE products (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      uuid NOT NULL REFERENCES organizations (id),
    category_id uuid,
    sku         text NOT NULL,
    name        text NOT NULL,
    unit        text NOT NULL,               -- unit, box, liter, meter...
    attributes  jsonb NOT NULL DEFAULT '{}', -- values that follow the category's schema
    min_stock   numeric NOT NULL DEFAULT 0 CHECK (min_stock >= 0),
    supplier    text,
    barcode     text,                        -- manufacturer's EAN, if any
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, category_id) REFERENCES categories (org_id, id),
    UNIQUE (org_id, sku),
    UNIQUE (org_id, barcode),                -- several nulls are allowed
    UNIQUE (org_id, id),
    -- Attributes are key: value pairs, so they have to be a JSON object.
    CONSTRAINT products_attributes_is_object CHECK (jsonb_typeof(attributes) = 'object')
);

-- How much of each product there is at each site. It is a summary: it only
-- changes inside the same transaction that inserts a movement (movements rule).
CREATE TABLE stock_levels (
    org_id     uuid NOT NULL REFERENCES organizations (id),
    product_id uuid NOT NULL,
    site_id    uuid NOT NULL,
    quantity   numeric NOT NULL DEFAULT 0,
    location   text,                         -- shelf, for example C0706
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- Composite primary key: one row per product + site pair.
    PRIMARY KEY (product_id, site_id),
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id),
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id),
    -- Negative stock is not allowed for now (a decision open to review in the spec).
    CONSTRAINT stock_levels_quantity_not_negative CHECK (quantity >= 0)
);

-- History of everything that comes in and goes out. It is the inventory's
-- source of truth. Convention: positive quantity = comes into the site,
-- negative = leaves the site.
CREATE TABLE movements (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations (id),
    product_id      uuid NOT NULL,
    site_id         uuid NOT NULL,
    user_id         uuid NOT NULL,
    type            text NOT NULL CHECK (type IN ('in', 'out', 'adjustment', 'transfer')),
    quantity        numeric NOT NULL,
    note            text,
    transfer_id     uuid,  -- links what leaves one site with what enters the other
    idempotency_key text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id),
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id),
    FOREIGN KEY (org_id, user_id) REFERENCES users (org_id, id),
    -- Idempotency: the client generates a unique key per movement. If the
    -- network fails and it retries with the same key, the database rejects the
    -- duplicate and the stock is not subtracted twice.
    CONSTRAINT movements_idempotency UNIQUE (org_id, idempotency_key),
    -- The sign of the quantity has to match the type.
    CONSTRAINT movements_sign_matches_type CHECK (
        (type = 'in' AND quantity > 0)
        OR (type = 'out' AND quantity < 0)
        OR (type IN ('adjustment', 'transfer') AND quantity <> 0)
    ),
    -- Only transfers carry transfer_id, and all of them do.
    CONSTRAINT movements_transfer_has_id CHECK (
        (type = 'transfer') = (transfer_id IS NOT NULL)
    )
);

-- Indexes: they speed up the most common lookups.

-- A product's history, newest first.
CREATE INDEX movements_product_date ON movements (org_id, product_id, created_at DESC);
-- A site's history.
CREATE INDEX movements_site_date ON movements (org_id, site_id, created_at DESC);
-- Find the two rows of a transfer.
CREATE INDEX movements_transfer ON movements (transfer_id) WHERE transfer_id IS NOT NULL;
-- See everything at a site (the primary key starts with product, not site).
CREATE INDEX stock_levels_site ON stock_levels (site_id);
-- Fuzzy search with pg_trgm: tolerates typos in name and SKU.
CREATE INDEX products_name_trgm ON products USING gin (name gin_trgm_ops);
CREATE INDEX products_sku_trgm ON products USING gin (sku gin_trgm_ops);

-- +goose Down

-- Dropped in reverse order: first the tables that point to others.
-- Indexes are dropped together with their table.
DROP TABLE IF EXISTS movements;
DROP TABLE IF EXISTS stock_levels;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS sites;
DROP TABLE IF EXISTS organizations;
