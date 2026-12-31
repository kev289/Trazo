-- Categories with attribute templates, site management and natural ordering.
--
-- 1. natural_sort: an ICU collation that compares the digits inside a text as
--    numbers ("kn" = numeric ordering). With the default collation the text
--    is compared character by character, so "Screw M10" comes before
--    "Screw M6" ("1" < "6"). With natural_sort, M6 comes before M8 and M10,
--    the way a person reads them. It is case-insensitive at the first level,
--    so "screw m8" sits between "Screw M6" and "Screw M10".
--    Used as: ORDER BY name COLLATE natural_sort
--
-- 2. sites.active: sites are deactivated, not deleted, for the same reason as
--    users: their movements must keep pointing to them. An inactive site
--    takes no new movements and no new users (see internal/sites).
--
-- 3. An index to find the products of a category (deleting a category, and
--    checking a new template against the products that already use it).

-- +goose Up
CREATE COLLATION IF NOT EXISTS natural_sort (provider = icu, locale = 'und-u-kn');

ALTER TABLE sites ADD COLUMN active boolean NOT NULL DEFAULT true;

CREATE INDEX products_category ON products (org_id, category_id) WHERE category_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS products_category;
ALTER TABLE sites DROP COLUMN IF EXISTS active;
DROP COLLATION IF EXISTS natural_sort;
