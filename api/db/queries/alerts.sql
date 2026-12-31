-- Queries of the alerts module (internal/alerts).
--
-- How an alert is checked (Evaluate in internal/alerts/repo.go), all in one
-- transaction:
--   1. LockStockForAlert locks the stock row of the product + site and reads
--      its quantity, its effective minimum and whether it is low.
--   2. If it is low: open an alert, or refresh the active one.
--      If it is not: resolve the active alert, if there is one.
-- The lock in step 1 makes two checks of the same product + site run one
-- after the other, and each one reads the newest committed stock. So the
-- last check always sees the last movement, and the alerts never drift.

-- FOR NO KEY UPDATE OF sl: locks only the stock row (not the product or the
-- site). It waits for a movement that is changing that row, and a movement
-- waits for it; a check takes a few milliseconds.
-- name: LockStockForAlert :one
SELECT
    sl.quantity,
    coalesce(sl.min_quantity, p.min_stock)::numeric AS min_quantity,
    stock_below_minimum(sl.quantity, coalesce(sl.min_quantity, p.min_stock), s.active)::boolean AS below
FROM stock_levels sl
JOIN products p ON p.org_id = sl.org_id AND p.id = sl.product_id
JOIN sites s ON s.org_id = sl.org_id AND s.id = sl.site_id
WHERE sl.org_id = @org_id AND sl.product_id = @product_id AND sl.site_id = @site_id
FOR NO KEY UPDATE OF sl;

-- name: GetActiveAlert :one
SELECT * FROM stock_alerts
WHERE org_id = @org_id AND product_id = @product_id AND site_id = @site_id AND resolved_at IS NULL;

-- name: OpenAlert :one
INSERT INTO stock_alerts (org_id, product_id, site_id, quantity, min_quantity)
VALUES (@org_id, @product_id, @site_id, @quantity, @min_quantity)
RETURNING *;

-- The stock or the minimum changed while the alert stays active.
-- name: RefreshAlert :one
UPDATE stock_alerts
SET quantity = @quantity, min_quantity = @min_quantity, updated_at = now()
WHERE id = @id AND resolved_at IS NULL
RETURNING *;

-- name: ResolveAlert :one
UPDATE stock_alerts
SET quantity = @quantity, min_quantity = @min_quantity, resolved_at = now(), updated_at = now()
WHERE id = @id AND resolved_at IS NULL
RETURNING *;

-- The stock rows a notification without product or without site covers (a
-- product's default minimum changed, or a site was deactivated).
-- name: StockRowsInScope :many
SELECT product_id, site_id FROM stock_levels
WHERE org_id = @org_id
  AND (sqlc.narg('product_id')::uuid IS NULL OR product_id = sqlc.narg('product_id')::uuid)
  AND (sqlc.narg('site_id')::uuid IS NULL OR site_id = sqlc.narg('site_id')::uuid);

-- The safety net: every product + site whose alert does not match its stock
-- (low without an active alert, an active alert that is no longer low, or an
-- active alert with an old quantity or minimum). Usually it returns nothing;
-- it catches notifications lost while the worker was down or reconnecting.
-- org_id NULL = every organization.
-- name: SweepCandidates :many
SELECT sl.org_id, sl.product_id, sl.site_id
FROM stock_levels sl
JOIN products p ON p.org_id = sl.org_id AND p.id = sl.product_id
JOIN sites s ON s.org_id = sl.org_id AND s.id = sl.site_id
LEFT JOIN stock_alerts a
       ON a.product_id = sl.product_id AND a.site_id = sl.site_id AND a.resolved_at IS NULL
WHERE (sqlc.narg('org_id')::uuid IS NULL OR sl.org_id = sqlc.narg('org_id')::uuid)
  AND (
       stock_below_minimum(sl.quantity, coalesce(sl.min_quantity, p.min_stock), s.active) <> (a.id IS NOT NULL)
    OR a.quantity <> sl.quantity
    OR a.min_quantity <> coalesce(sl.min_quantity, p.min_stock)
  )
ORDER BY sl.org_id, sl.product_id, sl.site_id
LIMIT @row_limit;

-- Active alerts of an organization: the ones nobody has seen first, then the
-- newest. site_id NULL = every site (an admin); an operator only gets theirs.
-- name: ListActiveAlerts :many
SELECT
    a.id, a.product_id, p.sku, p.name AS product_name, p.unit,
    a.site_id, s.name AS site_name,
    a.quantity, a.min_quantity, a.opened_at, a.updated_at,
    a.acknowledged_at, u.name AS acknowledged_by_name
FROM stock_alerts a
JOIN products p ON p.org_id = a.org_id AND p.id = a.product_id
JOIN sites s ON s.org_id = a.org_id AND s.id = a.site_id
LEFT JOIN users u ON u.org_id = a.org_id AND u.id = a.acknowledged_by
WHERE a.org_id = @org_id
  AND a.resolved_at IS NULL
  AND (sqlc.narg('site_id')::uuid IS NULL OR a.site_id = sqlc.narg('site_id')::uuid)
ORDER BY (a.acknowledged_at IS NOT NULL), a.opened_at DESC, a.id
LIMIT @row_limit;

-- For the badge in the dock: how many are active, and how many of those
-- nobody has seen yet.
-- name: CountActiveAlerts :one
SELECT
    count(*) AS active,
    count(*) FILTER (WHERE acknowledged_at IS NULL) AS unacknowledged
FROM stock_alerts
WHERE org_id = @org_id
  AND resolved_at IS NULL
  AND (sqlc.narg('site_id')::uuid IS NULL OR site_id = sqlc.narg('site_id')::uuid);

-- name: GetAlert :one
SELECT * FROM stock_alerts
WHERE org_id = @org_id AND id = @id;

-- Marks an active alert as seen. Acknowledging it twice keeps the first time
-- and the first person. A resolved alert returns no row.
-- name: AcknowledgeAlert :one
UPDATE stock_alerts
SET acknowledged_at = coalesce(acknowledged_at, now()),
    acknowledged_by = coalesce(acknowledged_by, @user_id)
WHERE org_id = @org_id AND id = @id AND resolved_at IS NULL
RETURNING *;
