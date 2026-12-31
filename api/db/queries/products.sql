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
    attributes, min_stock, supplier, barcode
) VALUES (
    @org_id, @category_id, @sku, @name, @unit,
    @attributes, @min_stock, @supplier, @barcode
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

-- Simple pagination with LIMIT and OFFSET. natural_sort (migration 0005) puts
-- "Screw M6" before "Screw M10". The id at the end of ORDER BY keeps the order
-- stable even if two products have the same name.
-- name: ListProducts :many
SELECT * FROM products
WHERE org_id = @org_id
ORDER BY name COLLATE natural_sort, id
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
SELECT * FROM products
WHERE org_id = @org_id
  AND (
       word_similarity(@q::text, name) >= 0.3
    OR word_similarity(@q::text, sku) >= 0.3
    OR name ILIKE '%' || @q::text || '%'
    OR sku ILIKE '%' || @q::text || '%'
    OR barcode = @q::text
  )
ORDER BY
  CASE
    WHEN lower(sku) = lower(@q::text) OR barcode = @q::text THEN 0
    WHEN name ~* ('(^|[^[:alnum:]])' || regexp_replace(@q::text, '([^[:alnum:][:space:]])', '\\\1', 'g') || '($|[^[:digit:]])')
      OR sku ~* ('(^|[^[:alnum:]])' || regexp_replace(@q::text, '([^[:alnum:][:space:]])', '\\\1', 'g') || '($|[^[:digit:]])') THEN 1
    WHEN name ILIKE '%' || @q::text || '%' OR sku ILIKE '%' || @q::text || '%' THEN 2
    ELSE 3
  END,
  greatest(word_similarity(@q::text, name), word_similarity(@q::text, sku)) DESC,
  name COLLATE natural_sort,
  id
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
