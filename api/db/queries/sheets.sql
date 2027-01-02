-- Queries of the spreadsheet import and export (internal/sheets).

-- The categories an import can match by name.
-- name: SheetCategories :many
SELECT id, name, attribute_schema FROM categories WHERE org_id = @org_id;

-- The active sites an import can match by name.
-- name: SheetSites :many
SELECT id, name FROM sites WHERE org_id = @org_id AND active;

-- Which of the SKUs (in lowercase: "tor-1" and "TOR-1" are the same code for
-- a person) and barcodes of a file are already taken.
-- name: SheetTakenCodes :many
SELECT sku, barcode FROM products
WHERE org_id = @org_id AND (lower(sku) = ANY(@skus::text[]) OR barcode = ANY(@barcodes::text[]));

-- Sets where a product is kept at a site, once its stock row exists.
-- name: SetStockLocation :exec
UPDATE stock_levels SET location = @location
WHERE org_id = @org_id AND product_id = @product_id AND site_id = @site_id;

-- Creates the stock row of a product at a site with 0, when an import gives
-- a location but no quantity. Nothing happens if it already exists.
-- name: SheetEnsureStockLevel :exec
INSERT INTO stock_levels (org_id, product_id, site_id, quantity)
VALUES (@org_id, @product_id, @site_id, 0)
ON CONFLICT (product_id, site_id) DO NOTHING;

-- Every product with its stock at each active site: one row per product and
-- site, and one row with no site for a product that never reached one. The
-- columns are the ones the import reads, so the file goes back in as is.
-- site_id NULL = every active site.
-- name: ExportProductRows :many
SELECT p.sku, p.name, p.unit, c.name AS category_name, p.supplier, p.barcode,
       p.min_stock, p.target_stock,
       s.name AS site_name, sl.location, sl.quantity, sl.min_quantity AS site_min_stock
FROM products p
LEFT JOIN categories c ON c.org_id = p.org_id AND c.id = p.category_id
LEFT JOIN stock_levels sl ON sl.org_id = p.org_id AND sl.product_id = p.id
    AND (sqlc.narg('site_id')::uuid IS NULL OR sl.site_id = sqlc.narg('site_id')::uuid)
    AND EXISTS (SELECT 1 FROM sites a WHERE a.org_id = sl.org_id AND a.id = sl.site_id AND a.active)
LEFT JOIN sites s ON s.org_id = sl.org_id AND s.id = sl.site_id
WHERE p.org_id = @org_id
ORDER BY p.name COLLATE natural_sort, p.id, s.name COLLATE natural_sort
LIMIT @row_limit;
