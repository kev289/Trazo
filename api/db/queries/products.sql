-- Queries for the products module. sqlc reads this file and generates one Go
-- function per query (see internal/platform/db/sqlcdb).
--
-- The "name" comment tells sqlc what to call the function and what it returns:
--   :one  -> one row (error pgx.ErrNoRows if there is none)
--   :many -> a list of rows
--
-- All of them filter by org_id: an organization never sees another one's products.

-- name: CreateProduct :one
INSERT INTO products (
    org_id, category_id, sku, name, unit,
    attributes, min_stock, target_stock, supplier, barcode
) VALUES (
    @org_id, @category_id, @sku, @name, @unit,
    @attributes, @min_stock, @target_stock, @supplier, @barcode
)
RETURNING *;

-- name: GetProduct :one
SELECT * FROM products
WHERE org_id = @org_id AND id = @id;

-- For the kiosk and the scanner: the code can be the SKU or the manufacturer's
-- barcode. If a code matches both, the SKU wins.
-- name: GetProductByCode :one
SELECT * FROM products
WHERE org_id = @org_id AND (sku = @code::text OR barcode = @code::text)
ORDER BY (sku = @code::text) DESC
LIMIT 1;

-- The list and the search share the same filters and the same stock columns:
--
--   site_id     (optional) the stock is counted at that site only; without it,
--               across every active site.
--   category_id (optional) only that category.
--   stock_state (optional) 'out', 'low' or 'ok':
--     out -> the stock in scope is 0 or less
--     low -> not out, and some active site in scope is at or below its
--            minimum (stock_below_minimum, migration 0006: the same rule as
--            the alerts, so both screens always agree)
--     ok  -> neither
--
-- The LATERAL subquery runs once per product: it sums the product's stock
-- in scope and works out its state, so WHERE can filter by it before
-- LIMIT/OFFSET and the pages stay right.

-- Simple pagination with LIMIT and OFFSET. natural_sort (migration 0005) puts
-- "Screw M6" before "Screw M10". The id at the end of ORDER BY keeps the order
-- stable even if two products have the same name.
-- name: ListProducts :many
SELECT p.*, st.stock, st.stock_state
FROM products p
CROSS JOIN LATERAL (
    SELECT agg.stock,
           (CASE WHEN agg.stock <= 0 THEN 'out' WHEN agg.any_low THEN 'low' ELSE 'ok' END)::text AS stock_state
    FROM (
        SELECT coalesce(sum(sl.quantity), 0)::numeric AS stock,
               coalesce(bool_or(stock_below_minimum(sl.quantity, coalesce(sl.min_quantity, p.min_stock), s.active)), false)::boolean AS any_low
        FROM stock_levels sl
        JOIN sites s ON s.org_id = sl.org_id AND s.id = sl.site_id AND s.active
        WHERE sl.org_id = p.org_id AND sl.product_id = p.id
          AND (sqlc.narg(site_id)::uuid IS NULL OR sl.site_id = sqlc.narg(site_id)::uuid)
    ) agg
) st
WHERE p.org_id = @org_id
  AND (sqlc.narg(category_id)::uuid IS NULL OR p.category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(stock_state)::text IS NULL OR st.stock_state = sqlc.narg(stock_state)::text)
ORDER BY p.name COLLATE natural_sort, p.id
LIMIT @row_limit OFFSET @row_offset;

-- Fuzzy search with pg_trgm (tolerates typos), ordered by relevance.
--
-- WHERE (which products match), same as before:
--   word_similarity(q, name) -> from 0 to 1, how much q looks like some part
--                               of name ("tornilo" vs "Tornillo M6")
--   ILIKE                    -> name contains q (references such as 202089)
-- 0.3 is the minimum similarity; it comes from testing ("gualla" vs "guaya"
-- gives 0.43). The functions do not use the gin index (ILIKE does); for
-- thousands of products it does not matter. If it ever weighs, switch to the
-- <% operator with that same threshold.
--
-- ORDER BY (which come first), in tiers:
--   0. the SKU or the barcode is exactly q
--   1. q appears as a whole "token": it starts a word and is not followed by
--      another digit. "M6" is a token of "Screw M6" and "Screw M6x20", but
--      not of "Screw M60". This is the fix for "M6 shows M10 first": with
--      trigrams alone, "M6" and "M10" share the trigram "  m", so M10 also
--      gets a score (0.33) and, when scores tie, the old ORDER BY name put
--      "M10" before "M6" ("1" < "6").
--   2. q appears anywhere (ILIKE)
--   3. only similar (typos)
-- Inside a tier: the most similar first, then natural order of the name
-- (natural_sort, migration 0005), then id so pages never repeat a row.
--
-- token_pattern escapes every character of q that is not a letter, digit or
-- space (a "." or "(" in a reference must not act as regex syntax), and
-- wraps it: (^|[^[:alnum:]]) q ($|[^[:digit:]]). ~* is a case-insensitive
-- regex match.
-- name: SearchProducts :many
SELECT p.*, st.stock, st.stock_state
FROM products p
CROSS JOIN LATERAL (
    SELECT agg.stock,
           (CASE WHEN agg.stock <= 0 THEN 'out' WHEN agg.any_low THEN 'low' ELSE 'ok' END)::text AS stock_state
    FROM (
        SELECT coalesce(sum(sl.quantity), 0)::numeric AS stock,
               coalesce(bool_or(stock_below_minimum(sl.quantity, coalesce(sl.min_quantity, p.min_stock), s.active)), false)::boolean AS any_low
        FROM stock_levels sl
        JOIN sites s ON s.org_id = sl.org_id AND s.id = sl.site_id AND s.active
        WHERE sl.org_id = p.org_id AND sl.product_id = p.id
          AND (sqlc.narg(site_id)::uuid IS NULL OR sl.site_id = sqlc.narg(site_id)::uuid)
    ) agg
) st
WHERE p.org_id = @org_id
  AND (sqlc.narg(category_id)::uuid IS NULL OR p.category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(stock_state)::text IS NULL OR st.stock_state = sqlc.narg(stock_state)::text)
  AND (
       word_similarity(@q::text, p.name) >= 0.3
    OR word_similarity(@q::text, p.sku) >= 0.3
    OR p.name ILIKE '%' || @q::text || '%'
    OR p.sku ILIKE '%' || @q::text || '%'
    OR p.barcode = @q::text
  )
ORDER BY
  CASE
    WHEN lower(p.sku) = lower(@q::text) OR p.barcode = @q::text THEN 0
    WHEN p.name ~* ('(^|[^[:alnum:]])' || regexp_replace(@q::text, '([^[:alnum:][:space:]])', '\\\1', 'g') || '($|[^[:digit:]])')
      OR p.sku ~* ('(^|[^[:alnum:]])' || regexp_replace(@q::text, '([^[:alnum:][:space:]])', '\\\1', 'g') || '($|[^[:digit:]])') THEN 1
    WHEN p.name ILIKE '%' || @q::text || '%' OR p.sku ILIKE '%' || @q::text || '%' THEN 2
    ELSE 3
  END,
  greatest(word_similarity(@q::text, p.name), word_similarity(@q::text, p.sku)) DESC,
  p.name COLLATE natural_sort,
  p.id
LIMIT @row_limit OFFSET @row_offset;

-- Replaces every editable field (PUT). org_id and id never change.
-- name: UpdateProduct :one
UPDATE products SET
    category_id = @category_id,
    sku         = @sku,
    name        = @name,
    unit        = @unit,
    attributes  = @attributes,
    min_stock   = @min_stock,
    target_stock = @target_stock,
    supplier    = @supplier,
    barcode     = @barcode
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- How much of the product there is at each site (for the detail view).
-- site_min_stock is the minimum set for that site (null = none), and
-- min_stock the one that applies: the site's, or else the product's.
-- name: ProductStockLevels :many
SELECT sl.site_id, s.name AS site_name, sl.quantity, sl.location, sl.updated_at,
       sl.min_quantity AS site_min_stock,
       coalesce(sl.min_quantity, p.min_stock)::numeric AS min_stock
FROM stock_levels sl
JOIN sites s ON s.org_id = sl.org_id AND s.id = sl.site_id
JOIN products p ON p.org_id = sl.org_id AND p.id = sl.product_id
WHERE sl.org_id = @org_id AND sl.product_id = @product_id
ORDER BY s.name COLLATE natural_sort;

-- The stock of a page of products at each active site, for the "By site"
-- column of the list.
-- name: ProductsStockBySite :many
SELECT sl.product_id, sl.site_id, s.name AS site_name, sl.quantity
FROM stock_levels sl
JOIN sites s ON s.org_id = sl.org_id AND s.id = sl.site_id AND s.active
WHERE sl.org_id = @org_id AND sl.product_id = ANY(@product_ids::uuid[])
ORDER BY s.name COLLATE natural_sort, s.id;

-- Sets the minimum of a product at one site. If the product never reached
-- the site, its stock row is created with 0: that is not a movement, it only
-- says "this site should keep this much". Only an active site of the same
-- organization takes a minimum; with any other site no row is returned.
-- name: SetSiteMinStock :one
INSERT INTO stock_levels (org_id, product_id, site_id, quantity, min_quantity)
SELECT @org_id, @product_id, s.id, 0, @min_quantity
FROM sites s
WHERE s.org_id = @org_id AND s.id = @site_id AND s.active
ON CONFLICT (product_id, site_id) DO UPDATE SET min_quantity = EXCLUDED.min_quantity
RETURNING site_id;

-- Goes back to the product's minimum at that site.
-- name: ClearSiteMinStock :exec
UPDATE stock_levels SET min_quantity = NULL
WHERE org_id = @org_id AND product_id = @product_id AND site_id = @site_id;

-- Whether a site of the organization exists and is active (to tell the
-- caller why SetSiteMinStock returned nothing).
-- name: SiteActive :one
SELECT active FROM sites WHERE org_id = @org_id AND id = @id;
