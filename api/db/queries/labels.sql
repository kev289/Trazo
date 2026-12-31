-- Queries for the labels module (GET /labels).
--
-- One query covers every way of choosing what to print. Each filter is
-- optional and "switches itself off" when its value is empty:
--   product_ids  -> an empty array means "any product"
--   category_id  -> NULL means "any category"
--   site_id      -> NULL means "any site"; with a site, only products that
--                   have a stock row there, and the label shows its location
-- The service decides which combinations make sense (see service.go).

-- name: LabelProducts :many
SELECT p.id, p.sku, p.name, sl.location
FROM products p
LEFT JOIN stock_levels sl
       ON sl.org_id = p.org_id
      AND sl.product_id = p.id
      AND sl.site_id = sqlc.narg('site_id')::uuid
WHERE p.org_id = @org_id
  AND (cardinality(@product_ids::uuid[]) = 0 OR p.id = ANY(@product_ids::uuid[]))
  AND (sqlc.narg('category_id')::uuid IS NULL OR p.category_id = sqlc.narg('category_id')::uuid)
  AND (sqlc.narg('site_id')::uuid IS NULL OR sl.site_id IS NOT NULL)
ORDER BY p.name, p.id
LIMIT @row_limit;
