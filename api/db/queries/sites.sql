-- Queries of the sites module.

-- Every site of the organization, in alphabetical order.
-- name: ListSites :many
SELECT id, name, created_at FROM sites
WHERE org_id = @org_id
ORDER BY name, id;
