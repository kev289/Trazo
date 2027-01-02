-- Physical counts (roadmap step 2).
--
-- A count compares what is on the shelf with what Trazo says, at one site.
-- A full count covers every product of the site; a cycle count covers part
-- of it: one category, one shelf (a location prefix such as "C07"), or both.
--
-- 1. counts: one per counting job. "open" while people count, then
--    "confirmed" (its differences became adjustment movements) or
--    "cancelled". A site has at most one open count, so two teams never count
--    the same shelf twice.
--
-- 2. count_lines: one per product. expected_quantity is the stock when the
--    count started (to show how much moved while counting). When a line is
--    counted, system_quantity keeps the stock at that moment: the difference
--    counted - system is what confirming records as an adjustment, so the
--    movements made after the line was counted are kept.

-- +goose Up
CREATE TABLE counts (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations (id),
    site_id         uuid NOT NULL,
    kind            text NOT NULL CHECK (kind IN ('full', 'cycle')),
    category_id     uuid,
    location_prefix text,
    note            text,
    status          text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'confirmed', 'cancelled')),
    created_by      uuid NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    closed_by       uuid,
    closed_at       timestamptz,
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id),
    FOREIGN KEY (org_id, category_id) REFERENCES categories (org_id, id),
    FOREIGN KEY (org_id, created_by) REFERENCES users (org_id, id),
    FOREIGN KEY (org_id, closed_by) REFERENCES users (org_id, id),
    UNIQUE (org_id, id),
    -- A full count has no scope; a cycle count has at least one.
    CONSTRAINT counts_scope CHECK (
        (kind = 'full' AND category_id IS NULL AND location_prefix IS NULL)
        OR (kind = 'cycle' AND (category_id IS NOT NULL OR location_prefix IS NOT NULL))
    ),
    CONSTRAINT counts_closed_pair CHECK (
        (status = 'open') = (closed_at IS NULL) AND (closed_at IS NULL) = (closed_by IS NULL)
    )
);

CREATE UNIQUE INDEX counts_one_open ON counts (site_id) WHERE status = 'open';
CREATE INDEX counts_org_date ON counts (org_id, created_at DESC);

CREATE TABLE count_lines (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id            uuid NOT NULL REFERENCES organizations (id),
    count_id          uuid NOT NULL,
    product_id        uuid NOT NULL,
    expected_quantity numeric NOT NULL,
    counted_quantity  numeric CHECK (counted_quantity >= 0),
    system_quantity   numeric,
    counted_by        uuid,
    counted_at        timestamptz,
    movement_id       uuid REFERENCES movements (id),
    FOREIGN KEY (org_id, count_id) REFERENCES counts (org_id, id),
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id),
    FOREIGN KEY (org_id, counted_by) REFERENCES users (org_id, id),
    UNIQUE (count_id, product_id),
    -- A counted line says who, when and against what stock.
    CONSTRAINT count_lines_counted_together CHECK (
        (counted_quantity IS NULL) = (system_quantity IS NULL)
        AND (counted_quantity IS NULL) = (counted_at IS NULL)
        AND (counted_quantity IS NULL) = (counted_by IS NULL)
    )
);

CREATE INDEX count_lines_count ON count_lines (count_id);

-- +goose Down
DROP TABLE IF EXISTS count_lines;
DROP TABLE IF EXISTS counts;
