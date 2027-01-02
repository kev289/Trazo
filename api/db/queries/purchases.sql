-- Queries of the purchase lists module (internal/purchases).
--
-- The suggested quantity of a product is its target stock minus what the
-- site has now. The target is the product's target_stock or, when it has
-- none, twice the effective minimum; it is never below that minimum, so
-- buying the suggested quantity always clears the alert.

-- The products of a site that have an active alert, with what the list
-- needs to suggest a quantity.
-- name: PurchaseSuggestions :many
SELECT
    p.id AS product_id, p.supplier,
    sl.quantity,
    greatest(
        coalesce(p.target_stock, 2 * coalesce(sl.min_quantity, p.min_stock)),
        coalesce(sl.min_quantity, p.min_stock)
    )::numeric AS target
FROM stock_alerts a
JOIN products p ON p.org_id = a.org_id AND p.id = a.product_id
JOIN stock_levels sl ON sl.org_id = a.org_id AND sl.product_id = a.product_id AND sl.site_id = a.site_id
WHERE a.org_id = @org_id AND a.site_id = @site_id AND a.resolved_at IS NULL
ORDER BY p.supplier NULLS LAST, p.name COLLATE natural_sort, p.id;

-- name: CreatePurchaseList :one
INSERT INTO purchase_lists (org_id, site_id, created_by)
VALUES (@org_id, @site_id, @created_by)
RETURNING *;

-- name: InsertPurchaseItem :one
INSERT INTO purchase_list_items (org_id, list_id, product_id, supplier, quantity)
VALUES (@org_id, @list_id, @product_id, @supplier, @quantity)
RETURNING *;

-- The product's supplier, copied onto a new item.
-- name: ProductSupplier :one
SELECT supplier FROM products WHERE org_id = @org_id AND id = @id;

-- The open list of a site, if it has one.
-- name: OpenPurchaseListOfSite :one
SELECT id FROM purchase_lists
WHERE org_id = @org_id AND site_id = @site_id AND status = 'open';

-- A list with the names the screen shows.
-- name: GetPurchaseList :one
SELECT pl.*, s.name AS site_name, cu.name AS created_by_name, xu.name AS closed_by_name
FROM purchase_lists pl
JOIN sites s ON s.org_id = pl.org_id AND s.id = pl.site_id
JOIN users cu ON cu.org_id = pl.org_id AND cu.id = pl.created_by
LEFT JOIN users xu ON xu.org_id = pl.org_id AND xu.id = pl.closed_by
WHERE pl.org_id = @org_id AND pl.id = @id;

-- Locks a list until the transaction ends, so two people cannot receive,
-- cancel or edit it at the same moment.
-- name: LockPurchaseList :one
SELECT status, site_id FROM purchase_lists
WHERE org_id = @org_id AND id = @id
FOR UPDATE;

-- The lists of an organization, newest first, with how many items each has.
-- site_id NULL = every site; status NULL = any.
-- name: ListPurchaseLists :many
SELECT pl.id, pl.site_id, s.name AS site_name, pl.status, pl.created_at, pl.closed_at,
       cu.name AS created_by_name,
       (SELECT count(*) FROM purchase_list_items i WHERE i.list_id = pl.id)::int AS item_count
FROM purchase_lists pl
JOIN sites s ON s.org_id = pl.org_id AND s.id = pl.site_id
JOIN users cu ON cu.org_id = pl.org_id AND cu.id = pl.created_by
WHERE pl.org_id = @org_id
  AND (sqlc.narg('site_id')::uuid IS NULL OR pl.site_id = sqlc.narg('site_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR pl.status = sqlc.narg('status')::text)
ORDER BY pl.created_at DESC, pl.id
LIMIT @row_limit;

-- The items of a list, grouped by supplier (no supplier last), with the
-- current stock, minimum and target of each product at the list's site.
-- name: ListPurchaseItems :many
SELECT
    i.id, i.product_id, p.sku, p.name AS product_name, p.unit,
    i.supplier, i.quantity, i.received_quantity, i.movement_id,
    coalesce(sl.quantity, 0)::numeric AS stock,
    coalesce(sl.min_quantity, p.min_stock)::numeric AS min_stock,
    greatest(
        coalesce(p.target_stock, 2 * coalesce(sl.min_quantity, p.min_stock)),
        coalesce(sl.min_quantity, p.min_stock)
    )::numeric AS target_stock
FROM purchase_list_items i
JOIN purchase_lists pl ON pl.id = i.list_id
JOIN products p ON p.org_id = i.org_id AND p.id = i.product_id
LEFT JOIN stock_levels sl ON sl.product_id = i.product_id AND sl.site_id = pl.site_id
WHERE i.org_id = @org_id AND i.list_id = @list_id
ORDER BY i.supplier COLLATE natural_sort NULLS LAST, p.name COLLATE natural_sort, i.id;

-- name: UpdatePurchaseItem :one
UPDATE purchase_list_items
SET quantity = @quantity, supplier = @supplier
WHERE org_id = @org_id AND list_id = @list_id AND id = @id
RETURNING id;

-- name: DeletePurchaseItem :one
DELETE FROM purchase_list_items
WHERE org_id = @org_id AND list_id = @list_id AND id = @id
RETURNING id;

-- The items of a list to receive, in a fixed order (product id), so the
-- stock rows are always locked in the same order.
-- name: PurchaseItemsToReceive :many
SELECT id, product_id, quantity FROM purchase_list_items
WHERE org_id = @org_id AND list_id = @list_id
ORDER BY product_id;

-- name: SetPurchaseItemReceived :exec
UPDATE purchase_list_items
SET received_quantity = @received_quantity, movement_id = @movement_id
WHERE org_id = @org_id AND id = @id;

-- name: ClosePurchaseList :exec
UPDATE purchase_lists
SET status = @status, closed_by = @closed_by, closed_at = now()
WHERE org_id = @org_id AND id = @id AND status = 'open';
