-- Queries for user management (admin only).
-- All of them filter by org_id: an admin only sees and touches the users of
-- their own company.

-- name: ListUsers :many
SELECT id, org_id, site_id, name, badge, role, email, active, created_at
FROM users
WHERE org_id = @org_id
ORDER BY name, id;

-- name: DeactivateUser :one
UPDATE users
SET active = false
WHERE org_id = @org_id AND id = @id
RETURNING id, org_id, site_id, name, badge, role, email, active, created_at;
