-- Purchase lists (roadmap step 2).
--
-- 1. products.target_stock: how much of the product a site should have after
--    a purchase. NULL means "twice the minimum". The list suggests
--    target - current stock for every product with an active alert.
--
-- 2. purchase_lists: one list per site, for whoever buys. It is not a
--    purchase order: no approvals, prices or invoices. A list is "open" while
--    it is being prepared and bought, and ends "received" (its entries were
--    recorded as movements) or "cancelled". A site has at most one open list
--    (partial unique index), so two people never prepare two lists for the
--    same shelf.
--
-- 3. purchase_list_items: what to buy. The supplier is copied from the
--    product when the item is added, and can be changed on the list without
--    touching the product. When the list is received, each item with a
--    received quantity gets its "in" movement, and movement_id points to it.

-- +goose Up
ALTER TABLE products
    ADD COLUMN target_stock numeric,
    ADD CONSTRAINT products_target_stock_not_negative CHECK (target_stock >= 0);

CREATE TABLE purchase_lists (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      uuid NOT NULL REFERENCES organizations (id),
    site_id     uuid NOT NULL,
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'received', 'cancelled')),
    created_by  uuid NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    closed_by   uuid,                   -- who received or cancelled it
    closed_at   timestamptz,
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id),
    FOREIGN KEY (org_id, created_by) REFERENCES users (org_id, id),
    FOREIGN KEY (org_id, closed_by) REFERENCES users (org_id, id),
    UNIQUE (org_id, id),
    -- An open list has not been closed; a closed one says who and when.
    CONSTRAINT purchase_lists_closed_pair CHECK (
        (status = 'open') = (closed_at IS NULL) AND (closed_at IS NULL) = (closed_by IS NULL)
    )
);

-- At most one open list per site.
CREATE UNIQUE INDEX purchase_lists_one_open ON purchase_lists (site_id) WHERE status = 'open';
-- The lists of an organization, newest first.
CREATE INDEX purchase_lists_org_date ON purchase_lists (org_id, created_at DESC);

CREATE TABLE purchase_list_items (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id            uuid NOT NULL REFERENCES organizations (id),
    list_id           uuid NOT NULL,
    product_id        uuid NOT NULL,
    supplier          text,
    quantity          numeric NOT NULL CHECK (quantity > 0),
    received_quantity numeric CHECK (received_quantity >= 0),
    movement_id       uuid REFERENCES movements (id),
    created_at        timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, list_id) REFERENCES purchase_lists (org_id, id),
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id),
    -- A product appears once per list; to buy more, change its quantity.
    UNIQUE (list_id, product_id),
    -- Only a received quantity above 0 creates a movement.
    CONSTRAINT purchase_list_items_movement_needs_quantity CHECK (
        movement_id IS NULL OR received_quantity > 0
    )
);

CREATE INDEX purchase_list_items_list ON purchase_list_items (list_id);

-- +goose Down
DROP TABLE IF EXISTS purchase_list_items;
DROP TABLE IF EXISTS purchase_lists;
ALTER TABLE products
    DROP CONSTRAINT IF EXISTS products_target_stock_not_negative,
    DROP COLUMN IF EXISTS target_stock;
