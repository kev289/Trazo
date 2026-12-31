-- Queries of the categories module. A category is a product type with an
-- attribute template (attribute_schema): the fields its products ask for.
-- All of them filter by org_id.

-- Every category with how many products use it (the screen shows it, and a
-- category in use cannot be deleted).
-- name: ListCategories :many
SELECT c.id, c.name, c.attribute_schema, c.created_at,
       (SELECT count(*) FROM products p
        WHERE p.org_id = c.org_id AND p.category_id = c.id) AS product_count
FROM categories c
WHERE c.org_id = @org_id
ORDER BY c.name COLLATE natural_sort, c.id;

-- name: GetCategory :one
SELECT c.id, c.name, c.attribute_schema, c.created_at,
       (SELECT count(*) FROM products p
        WHERE p.org_id = c.org_id AND p.category_id = c.id) AS product_count
FROM categories c
WHERE c.org_id = @org_id AND c.id = @id;

-- Locks the category row until the transaction ends, so two people who edit
-- the same template at the same time wait for each other.
-- name: LockCategory :one
SELECT id FROM categories
WHERE org_id = @org_id AND id = @id
FOR UPDATE;

-- name: CreateCategory :one
INSERT INTO categories (org_id, name, attribute_schema)
VALUES (@org_id, @name, @attribute_schema)
RETURNING id, name, attribute_schema, created_at;

-- name: UpdateCategory :one
UPDATE categories
SET name = @name, attribute_schema = @attribute_schema
WHERE org_id = @org_id AND id = @id
RETURNING id, name, attribute_schema, created_at;

-- Products are never deleted in cascade: if a product points to the category,
-- the foreign key rejects the delete and the code answers category_in_use.
-- name: DeleteCategory :execrows
DELETE FROM categories
WHERE org_id = @org_id AND id = @id;

-- The attributes of every product of a category, to check them against a new
-- template before saving it.
-- name: CategoryProductAttributes :many
SELECT id, attributes FROM products
WHERE org_id = @org_id AND category_id = @category_id;

-- A category's attribute schema, to validate a product's attributes (used by
-- the products module).
-- name: GetCategorySchema :one
SELECT attribute_schema FROM categories
WHERE org_id = @org_id AND id = @id;
