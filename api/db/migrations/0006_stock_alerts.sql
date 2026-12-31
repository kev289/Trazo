-- Minimum stock per site and stock alerts.
--
-- 1. stock_levels.min_quantity: the minimum of a product at one site. NULL
--    means "use the product's min_stock", which works as the default for
--    every site. So the effective minimum is
--    coalesce(stock_levels.min_quantity, products.min_stock).
--    The quantity of stock_levels still only changes with a movement; the
--    minimum is a setting, and an admin changes it directly.
--
-- 2. stock_alerts: one row per time a product went low at a site. The alert
--    is "active" while resolved_at is NULL. The partial unique index allows
--    only one active alert per product + site, so two workers (or two copies
--    of the API) can never open the same alert twice. When the stock goes
--    back above the minimum, the worker fills resolved_at; if it drops again
--    later, that is a new alert with a new id.
--
-- 3. stock_below_minimum(): the rule of when a stock is low, in one place.
--    Both the worker and its periodic sweep use it (db/queries/alerts.sql).
--
-- 4. Triggers that announce changes with pg_notify on the channel
--    "stock_changed". Postgres only delivers a notification when the
--    transaction that sent it commits, so a rolled-back movement never wakes
--    the worker. The payload is JSON: {"org_id", "product_id", "site_id"}, and
--    product_id or site_id may be null (null = every product, or every site).
--    Any listener can use the channel; today only internal/alerts does.

-- +goose Up
ALTER TABLE stock_levels
    ADD COLUMN min_quantity numeric,
    ADD CONSTRAINT stock_levels_min_quantity_not_negative CHECK (min_quantity >= 0);

CREATE TABLE stock_alerts (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations (id),
    product_id      uuid NOT NULL,
    site_id         uuid NOT NULL,
    quantity        numeric NOT NULL,          -- stock the last time it was checked
    min_quantity    numeric NOT NULL,          -- effective minimum the last time it was checked
    opened_at       timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    acknowledged_at timestamptz,               -- someone saw it (it stays active)
    acknowledged_by uuid,
    resolved_at     timestamptz,               -- the stock went back above the minimum
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id),
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id),
    FOREIGN KEY (org_id, acknowledged_by) REFERENCES users (org_id, id),
    CONSTRAINT stock_alerts_acknowledged_pair CHECK ((acknowledged_at IS NULL) = (acknowledged_by IS NULL))
);

-- At most one active alert per product + site.
CREATE UNIQUE INDEX stock_alerts_one_active ON stock_alerts (product_id, site_id) WHERE resolved_at IS NULL;
-- The list of an organization's active alerts.
CREATE INDEX stock_alerts_org_active ON stock_alerts (org_id, opened_at DESC) WHERE resolved_at IS NULL;

-- A stock is low when the site is active, a minimum is set (above 0) and the
-- quantity is at or below it. A minimum of 0 means "no minimum".
-- +goose StatementBegin
CREATE FUNCTION stock_below_minimum(quantity numeric, min_quantity numeric, site_active boolean)
RETURNS boolean
LANGUAGE sql IMMUTABLE
AS $$
    SELECT site_active AND min_quantity > 0 AND quantity <= min_quantity
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION notify_stock_changed() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_TABLE_NAME = 'stock_levels' THEN
        PERFORM pg_notify('stock_changed', json_build_object(
            'org_id', NEW.org_id, 'product_id', NEW.product_id, 'site_id', NEW.site_id)::text);
    ELSIF TG_TABLE_NAME = 'products' THEN
        -- The default minimum changed: every site of the product.
        PERFORM pg_notify('stock_changed', json_build_object(
            'org_id', NEW.org_id, 'product_id', NEW.id, 'site_id', NULL)::text);
    ELSIF TG_TABLE_NAME = 'sites' THEN
        -- A site was deactivated or reactivated: every product at the site.
        PERFORM pg_notify('stock_changed', json_build_object(
            'org_id', NEW.org_id, 'product_id', NULL, 'site_id', NEW.id)::text);
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER stock_levels_notify_insert
    AFTER INSERT ON stock_levels
    FOR EACH ROW EXECUTE FUNCTION notify_stock_changed();

CREATE TRIGGER stock_levels_notify_update
    AFTER UPDATE OF quantity, min_quantity ON stock_levels
    FOR EACH ROW
    WHEN (OLD.quantity IS DISTINCT FROM NEW.quantity OR OLD.min_quantity IS DISTINCT FROM NEW.min_quantity)
    EXECUTE FUNCTION notify_stock_changed();

CREATE TRIGGER products_notify_min_stock
    AFTER UPDATE OF min_stock ON products
    FOR EACH ROW
    WHEN (OLD.min_stock IS DISTINCT FROM NEW.min_stock)
    EXECUTE FUNCTION notify_stock_changed();

CREATE TRIGGER sites_notify_active
    AFTER UPDATE OF active ON sites
    FOR EACH ROW
    WHEN (OLD.active IS DISTINCT FROM NEW.active)
    EXECUTE FUNCTION notify_stock_changed();

-- +goose Down
DROP TRIGGER IF EXISTS sites_notify_active ON sites;
DROP TRIGGER IF EXISTS products_notify_min_stock ON products;
DROP TRIGGER IF EXISTS stock_levels_notify_update ON stock_levels;
DROP TRIGGER IF EXISTS stock_levels_notify_insert ON stock_levels;
DROP FUNCTION IF EXISTS notify_stock_changed();
DROP FUNCTION IF EXISTS stock_below_minimum(numeric, numeric, boolean);
DROP TABLE IF EXISTS stock_alerts;
ALTER TABLE stock_levels
    DROP CONSTRAINT IF EXISTS stock_levels_min_quantity_not_negative,
    DROP COLUMN IF EXISTS min_quantity;
