-- Sample data for local development (made up, not from any real company).
-- Safe to run several times: ON CONFLICT DO NOTHING does not duplicate anything.
--
--   psql "postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable" -f db/seeds/dev.sql
--
-- In dev mode (TRAZO_DEV_MODE=true) the API accepts the X-Org-ID header
-- without a session. Use this id: 00000000-0000-0000-0000-000000000001

INSERT INTO organizations (id, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'Demo Hardware Store')
ON CONFLICT DO NOTHING;

INSERT INTO sites (id, org_id, name)
VALUES ('00000000-0000-0000-0000-0000000000a1', '00000000-0000-0000-0000-000000000001', 'Main warehouse')
ON CONFLICT DO NOTHING;

INSERT INTO categories (id, org_id, name, attribute_schema)
VALUES (
    '00000000-0000-0000-0000-0000000000c1',
    '00000000-0000-0000-0000-000000000001',
    'Fasteners',
    '[
      {"key": "diameter_mm", "label": "Diameter", "type": "number", "unit": "mm", "required": true},
      {"key": "length_mm",   "label": "Length",   "type": "number", "unit": "mm", "required": true},
      {"key": "thread",      "label": "Thread",   "type": "option", "options": ["standard", "reverse"]},
      {"key": "head",        "label": "Head",     "type": "option", "options": ["hex", "allen", "phillips", "flat"]}
    ]'
)
ON CONFLICT DO NOTHING;
