-- Queries of the sites module.

-- The sites of the organization in natural order ("Site 2" before "Site 10").
-- With include_inactive = false only the active ones come back: that is what
-- the movement and user forms need. Settings asks for all of them.
-- name: ListSites :many
SELECT id, name, active, created_at FROM sites
WHERE org_id = @org_id AND (active OR @include_inactive::boolean)
ORDER BY name COLLATE natural_sort, id;

-- An admin adds a site (sign-up creates the first one with CreateSite in auth.sql).
-- name: AddSite :one
INSERT INTO sites (org_id, name)
VALUES (@org_id, @name)
RETURNING id, name, active, created_at;

-- name: RenameSite :one
UPDATE sites SET name = @name
WHERE org_id = @org_id AND id = @id
RETURNING id, name, active, created_at;

-- name: SetSiteActive :one
UPDATE sites SET active = @active
WHERE org_id = @org_id AND id = @id
RETURNING id, name, active, created_at;

-- Locks the site for a write that depends on it being active (a movement or a
-- new user). FOR SHARE: many movements can hold it at once, but deactivating
-- the site (LockSiteForChange) waits for them, and they wait for it.
-- name: LockSite :one
SELECT active FROM sites
WHERE org_id = @org_id AND id = @id
FOR SHARE;

-- Locks the site before deactivating it. FOR NO KEY UPDATE conflicts with
-- LockSite's FOR SHARE, so no movement can slip in while the site is checked.
-- name: LockSiteForChange :one
SELECT id, name, active, created_at FROM sites
WHERE org_id = @org_id AND id = @id
FOR NO KEY UPDATE;

-- How many other active sites the organization has (it must keep at least one).
-- name: CountOtherActiveSites :one
SELECT count(*) FROM sites
WHERE org_id = @org_id AND id <> @id AND active;

-- Active users assigned to the site: they would be left at a site that takes
-- no movements.
-- name: CountActiveUsersAtSite :one
SELECT count(*) FROM users
WHERE org_id = @org_id AND site_id = @site_id AND active;

-- Stock still at the site: it has to be moved out (transfer) or adjusted
-- before the site is closed, or it would be stuck there.
-- name: SiteStockTotal :one
SELECT coalesce(sum(quantity), 0)::numeric FROM stock_levels
WHERE org_id = @org_id AND site_id = @site_id;
