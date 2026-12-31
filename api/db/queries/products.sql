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

-- Simple pagination with LIMIT and OFFSET. The id at the end of ORDER BY keeps
-- the order stable even if two products have the same name.
-- name: ListProducts :many
SELECT * FROM products
WHERE org_id = @org_id
ORDER BY name, id
LIMIT @row_limit OFFSET @row_offset;

-- Fuzzy search with pg_trgm (tolerates typos).
--   word_similarity(q, name) -> from 0 to 1, how much q looks like some part
--                               of name ("tornilo" vs "Tornillo M6")
--   ILIKE                    -> name contains q (references such as 202089)
-- 0.3 is the minimum similarity; it comes from testing ("gualla" vs "guaya"
-- gives 0.43). The functions do not use the gin index (ILIKE does); for
-- thousands of products it does not matter. If it ever weighs, switch to the
-- <% operator with that same threshold. The closest matches come first.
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
ORDER BY greatest(word_similarity(@q::text, name), word_similarity(@q::text, sku)) DESC, name, id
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
-- name: ProductStockLevels :many
SELECT sl.site_id, s.name AS site_name, sl.quantity, sl.location, sl.updated_at
FROM stock_levels sl
JOIN sites s ON s.org_id = sl.org_id AND s.id = sl.site_id
WHERE sl.org_id = @org_id AND sl.product_id = @product_id
ORDER BY s.name;

-- A category's attribute schema, to validate a product's attributes. It lives
-- here because only products uses it for now; once the categories module
-- exists it can move there.
-- name: GetCategorySchema :one
SELECT attribute_schema FROM categories
WHERE org_id = @org_id AND id = @id;
