-- Queries of the movements module.
--
-- Recording a movement is always two writes in one transaction (see
-- internal/movements/repo.go):
--   1. InsertMovement: the history row.
--   2. EnsureStockLevel + ApplyStockChange: add the movement's quantity to
--      stock_levels.
-- If the second one fails (for example, the stock would go below zero), the
-- transaction is rolled back and the first one disappears too.

-- Inserts the movement unless another one already has the same idempotency
-- key in this organization. ON CONFLICT ... DO NOTHING makes the insert
-- return no row instead of failing: the code reads "no row" as "this is a
-- retry of a movement that was already recorded".
-- name: InsertMovement :one
INSERT INTO movements (
    org_id, product_id, site_id, user_id, type, quantity, note, transfer_id, idempotency_key
) VALUES (
    @org_id, @product_id, @site_id, @user_id, @type, @quantity, @note, @transfer_id, @idempotency_key
)
ON CONFLICT (org_id, idempotency_key) DO NOTHING
RETURNING *;

-- The movement already recorded with that key (to answer a retry).
-- name: GetMovementByKey :one
SELECT * FROM movements
WHERE org_id = @org_id AND idempotency_key = @idempotency_key;

-- Creates the stock row with 0 the first time a product reaches a site. If
-- it already exists, it does nothing. It always runs right before
-- ApplyStockChange, so that one only has to update.
--
-- Why not a single INSERT ... ON CONFLICT DO UPDATE: Postgres checks the
-- CHECK (quantity >= 0) on the row it is about to insert, before it looks for
-- a conflict, so an "insert -2, or else add -2" fails even when there is stock.
-- name: EnsureStockLevel :exec
INSERT INTO stock_levels (org_id, product_id, site_id, quantity)
VALUES (@org_id, @product_id, @site_id, 0)
ON CONFLICT (product_id, site_id) DO NOTHING;

-- Adds delta (positive or negative) to the stock of a product at a site.
--
-- It is a single UPDATE on purpose: Postgres locks the row while it adds, so
-- two stock outs at the same time wait for each other and never read the same
-- old quantity. If the result would be negative, the CHECK
-- stock_levels_quantity_not_negative fails and the whole transaction is
-- rolled back (including the row EnsureStockLevel may have just created).
-- name: ApplyStockChange :one
UPDATE stock_levels
SET quantity   = quantity + @delta,
    updated_at = now()
WHERE org_id = @org_id AND product_id = @product_id AND site_id = @site_id
RETURNING quantity;

-- Current stock of a product at a site (0 if it never reached that site).
-- name: GetStockQuantity :one
SELECT coalesce(
    (SELECT quantity FROM stock_levels
     WHERE org_id = @org_id AND product_id = @product_id AND site_id = @site_id),
    0
)::numeric AS quantity;

-- History, newest first, with optional filters. A filter that comes as NULL
-- is not applied (sqlc.narg makes the parameter nullable).
--
-- For a transfer it also brings the name of the other site
-- (counterpart_site_name), so the screen can say "to Site B" or "from Site A".
-- name: ListMovements :many
SELECT
    m.id, m.product_id, m.site_id, m.user_id, m.type, m.quantity, m.note,
    m.transfer_id, m.created_at,
    p.sku       AS product_sku,
    p.name      AS product_name,
    p.unit      AS product_unit,
    s.name      AS site_name,
    u.name      AS user_name,
    other.name  AS counterpart_site_name
FROM movements m
JOIN products p ON p.org_id = m.org_id AND p.id = m.product_id
JOIN sites s    ON s.org_id = m.org_id AND s.id = m.site_id
JOIN users u    ON u.org_id = m.org_id AND u.id = m.user_id
LEFT JOIN movements pair ON pair.org_id = m.org_id
                        AND pair.transfer_id = m.transfer_id
                        AND pair.id <> m.id
LEFT JOIN sites other ON other.org_id = pair.org_id AND other.id = pair.site_id
WHERE m.org_id = @org_id
  AND (sqlc.narg(product_id)::uuid IS NULL OR m.product_id = sqlc.narg(product_id)::uuid)
  AND (sqlc.narg(site_id)::uuid IS NULL OR m.site_id = sqlc.narg(site_id)::uuid)
  AND (sqlc.narg(created_from)::timestamptz IS NULL OR m.created_at >= sqlc.narg(created_from)::timestamptz)
  AND (sqlc.narg(created_to)::timestamptz IS NULL OR m.created_at < sqlc.narg(created_to)::timestamptz)
ORDER BY m.created_at DESC, m.id DESC
LIMIT @row_limit OFFSET @row_offset;
