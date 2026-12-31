-- Queries for the auth module: company sign-up, login and sessions.
--
-- No query returns password_hash except GetCredentials, the only one that
-- needs it (to compare at login).

-- name: CreateOrganization :one
INSERT INTO organizations (name)
VALUES (@name)
RETURNING *;

-- name: CreateSite :one
INSERT INTO sites (org_id, name)
VALUES (@org_id, @name)
RETURNING *;

-- Used by sign-up (first admin) and by user management.
-- name: CreateUser :one
INSERT INTO users (org_id, site_id, name, badge, role, email, password_hash)
VALUES (@org_id, @site_id, @name, @badge, @role, @email, @password_hash)
RETURNING id, org_id, site_id, name, badge, role, email, active, created_at;

-- Login: looks up the email across all organizations (the email is unique in
-- all of Trazo).
-- name: GetCredentials :one
SELECT id, org_id, password_hash, active
FROM users
WHERE email = @email;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, org_id, user_id, expires_at)
VALUES (@token_hash, @org_id, @user_id, @expires_at);

-- Used by the middleware on every request. An expired session, or one of a
-- deactivated user, returns nothing, so it counts as "no session".
-- name: GetSession :one
SELECT s.user_id, s.org_id, u.role, u.site_id
FROM sessions s
JOIN users u ON u.org_id = s.org_id AND u.id = s.user_id
WHERE s.token_hash = @token_hash
  AND s.expires_at > now()
  AND u.active;

-- name: DeleteSession :exec
DELETE FROM sessions
WHERE token_hash = @token_hash;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at <= now();

-- name: DeleteUserSessions :exec
DELETE FROM sessions
WHERE org_id = @org_id AND user_id = @user_id;

-- GET /me: the user with the name of their organization and site.
-- name: GetProfile :one
SELECT u.id, u.name, u.email, u.role, u.site_id,
       o.id AS org_id, o.name AS org_name,
       s.name AS site_name
FROM users u
JOIN organizations o ON o.id = u.org_id
LEFT JOIN sites s ON s.org_id = u.org_id AND s.id = u.site_id
WHERE u.org_id = @org_id AND u.id = @user_id;
