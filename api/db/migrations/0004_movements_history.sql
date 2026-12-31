-- Index for the organization-wide movement history (GET /movements without a
-- product or site filter). The indexes in 0002 start with product or site, so
-- they do not help when only org_id and the date are known.

-- +goose Up
CREATE INDEX movements_org_date ON movements (org_id, created_at DESC, id DESC);

-- +goose Down
DROP INDEX IF EXISTS movements_org_date;
