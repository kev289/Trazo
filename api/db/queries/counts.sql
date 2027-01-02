-- Queries of the physical counts module (internal/counts).

-- name: CreateCount :one
INSERT INTO counts (org_id, site_id, kind, category_id, location_prefix, note, created_by)
VALUES (@org_id, @site_id, @kind, @category_id, @location_prefix, @note, @created_by)
RETURNING id;

-- The products a new count covers, with their stock now: every product with
-- a stock row at the site, narrowed by category and by the start of the
-- location. The prefix is matched literally (LIKE wildcards are escaped).
-- name: InsertCountLines :execrows
INSERT INTO count_lines (org_id, count_id, product_id, expected_quantity)
SELECT sl.org_id, @count_id, sl.product_id, sl.quantity
FROM stock_levels sl
JOIN products p ON p.org_id = sl.org_id AND p.id = sl.product_id
WHERE sl.org_id = @org_id AND sl.site_id = @site_id
  AND (sqlc.narg('category_id')::uuid IS NULL OR p.category_id = sqlc.narg('category_id')::uuid)
  AND (sqlc.narg('location_prefix')::text IS NULL
       OR sl.location ILIKE replace(replace(replace(sqlc.narg('location_prefix')::text, '\', '\\'), '%', '\%'), '_', '\_') || '%');

-- The open count of a site, if any.
-- name: OpenCountOfSite :one
SELECT id FROM counts WHERE org_id = @org_id AND site_id = @site_id AND status = 'open';

-- name: GetCount :one
SELECT c.*, s.name AS site_name, cat.name AS category_name,
       cu.name AS created_by_name, xu.name AS closed_by_name
FROM counts c
JOIN sites s ON s.org_id = c.org_id AND s.id = c.site_id
LEFT JOIN categories cat ON cat.org_id = c.org_id AND cat.id = c.category_id
JOIN users cu ON cu.org_id = c.org_id AND cu.id = c.created_by
LEFT JOIN users xu ON xu.org_id = c.org_id AND xu.id = c.closed_by
WHERE c.org_id = @org_id AND c.id = @id;

-- The lines with the product's name, the stock now and who counted.
-- name: ListCountLines :many
SELECT l.id, l.product_id, p.sku, p.name AS product_name, p.unit, sl.location,
       l.expected_quantity, l.counted_quantity, l.system_quantity, l.counted_at,
       u.name AS counted_by_name, l.movement_id,
       coalesce(sl.quantity, 0)::numeric AS current_quantity
FROM count_lines l
JOIN counts c ON c.id = l.count_id
JOIN products p ON p.org_id = l.org_id AND p.id = l.product_id
LEFT JOIN stock_levels sl ON sl.product_id = l.product_id AND sl.site_id = c.site_id
LEFT JOIN users u ON u.org_id = l.org_id AND u.id = l.counted_by
WHERE l.org_id = @org_id AND l.count_id = @count_id
ORDER BY sl.location COLLATE natural_sort NULLS LAST, p.name COLLATE natural_sort, l.id;

-- name: ListCounts :many
SELECT c.id, c.site_id, s.name AS site_name, c.kind, c.status, c.created_at, c.closed_at,
       cat.name AS category_name, c.location_prefix, cu.name AS created_by_name,
       (SELECT count(*) FROM count_lines l WHERE l.count_id = c.id)::int AS line_count,
       (SELECT count(*) FROM count_lines l WHERE l.count_id = c.id AND l.counted_quantity IS NOT NULL)::int AS counted_count
FROM counts c
JOIN sites s ON s.org_id = c.org_id AND s.id = c.site_id
LEFT JOIN categories cat ON cat.org_id = c.org_id AND cat.id = c.category_id
JOIN users cu ON cu.org_id = c.org_id AND cu.id = c.created_by
WHERE c.org_id = @org_id
  AND (sqlc.narg('site_id')::uuid IS NULL OR c.site_id = sqlc.narg('site_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR c.status = sqlc.narg('status')::text)
ORDER BY c.created_at DESC, c.id
LIMIT @row_limit;

-- Locks a count until the transaction ends. A line that is counted takes a
-- shared lock (many people count at once); confirming or cancelling takes an
-- exclusive one, so it waits for the lines being written and they wait for it.
-- name: LockCountShare :one
SELECT status, site_id FROM counts WHERE org_id = @org_id AND id = @id FOR SHARE;

-- name: LockCount :one
SELECT status, site_id FROM counts WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- Records what was counted of a line and the stock at that moment. A null
-- count clears the line. The stock row is locked (FOR SHARE) so the stock
-- read and the count are of the same moment.
-- name: SetLineCounted :one
UPDATE count_lines l SET
    counted_quantity = @counted_quantity,
    system_quantity  = CASE WHEN @counted_quantity::numeric IS NULL THEN NULL ELSE
        coalesce((SELECT sl.quantity FROM stock_levels sl
                  WHERE sl.product_id = l.product_id AND sl.site_id = @site_id FOR SHARE), 0) END,
    counted_by = CASE WHEN @counted_quantity::numeric IS NULL THEN NULL ELSE @user_id::uuid END,
    counted_at = CASE WHEN @counted_quantity::numeric IS NULL THEN NULL ELSE now() END
WHERE l.org_id = @org_id AND l.count_id = @count_id AND l.id = @id
RETURNING l.id;

-- Adds a product that was found on the shelf but was not on the count
-- (a cycle count that missed it, or stock the system did not know about).
-- name: AddCountLine :one
INSERT INTO count_lines (org_id, count_id, product_id, expected_quantity)
SELECT @org_id, @count_id, p.id,
       coalesce((SELECT quantity FROM stock_levels WHERE product_id = p.id AND site_id = @site_id), 0)
FROM products p
WHERE p.org_id = @org_id AND p.id = @product_id
ON CONFLICT (count_id, product_id) DO UPDATE SET product_id = EXCLUDED.product_id
RETURNING id;

-- The counted lines to confirm, in product order (stock rows are locked in
-- a fixed order).
-- name: CountLinesToConfirm :many
SELECT id, product_id, counted_quantity, system_quantity
FROM count_lines
WHERE org_id = @org_id AND count_id = @count_id
ORDER BY product_id;

-- For "what was not counted is 0": the uncounted lines get 0 against the
-- stock now.
-- name: CountUncountedAsZero :exec
UPDATE count_lines l SET
    counted_quantity = 0,
    system_quantity = coalesce((SELECT sl.quantity FROM stock_levels sl
                                WHERE sl.product_id = l.product_id AND sl.site_id = @site_id FOR SHARE), 0),
    counted_by = @user_id, counted_at = now()
WHERE l.org_id = @org_id AND l.count_id = @count_id AND l.counted_quantity IS NULL;

-- name: SetCountLineMovement :exec
UPDATE count_lines SET movement_id = @movement_id WHERE org_id = @org_id AND id = @id;

-- name: CloseCount :exec
UPDATE counts SET status = @status, closed_by = @closed_by, closed_at = now()
WHERE org_id = @org_id AND id = @id AND status = 'open';

-- For the scanner: a product by its SKU or barcode.
-- name: CountProductByCode :one
SELECT id FROM products
WHERE org_id = @org_id AND (sku = @code::text OR barcode = @code::text)
ORDER BY (sku = @code::text) DESC
LIMIT 1;
