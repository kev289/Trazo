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
SELECT u.id, u.org_id, u.password_hash, u.active, o.status AS org_status
FROM users u
JOIN organizations o ON o.id = u.org_id
WHERE u.email = @email;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, org_id, user_id, expires_at, ip, user_agent)
VALUES (@token_hash, @org_id, @user_id, @expires_at, @ip, @user_agent);

-- Used by the middleware on every request. An expired session, or one of a
-- deactivated user or a suspended company, returns nothing, so it counts as
-- "no session".
-- name: GetSession :one
SELECT s.user_id, s.org_id, u.role, u.site_id, s.last_seen_at, s.created_at
FROM sessions s
JOIN users u ON u.org_id = s.org_id AND u.id = s.user_id
JOIN organizations o ON o.id = s.org_id
WHERE s.token_hash = @token_hash
  AND s.expires_at > now()
  AND u.active
  AND o.status = 'active';

-- RenewSession moves the idle expiry forward while the session is used, never
-- past its hard limit. It returns the new expiry.
-- name: RenewSession :one
UPDATE sessions
SET last_seen_at = now(),
    expires_at = least(now() + make_interval(secs => @idle_seconds::float8),
                       created_at + make_interval(secs => @max_seconds::float8))
WHERE token_hash = @token_hash
RETURNING expires_at;

-- Signing out everywhere, or changing the password, closes the other sessions.
-- name: DeleteOtherUserSessions :exec
DELETE FROM sessions
WHERE org_id = @org_id AND user_id = @user_id AND token_hash <> @keep_token_hash;

-- name: GetPasswordHash :one
SELECT password_hash FROM users
WHERE org_id = @org_id AND id = @user_id AND active;

-- name: SetPasswordHash :exec
UPDATE users SET password_hash = @password_hash
WHERE org_id = @org_id AND id = @user_id;

-- name: InsertAuthEvent :exec
INSERT INTO auth_events (org_id, user_id, email, kind, ip, user_agent)
VALUES (@org_id, @user_id, @email, @kind, @ip, @user_agent);

-- The organization's recent sign-ins and account changes, for its admins.
-- name: ListAuthEvents :many
SELECT e.id, e.kind, e.email, e.ip, e.user_agent, e.created_at, e.user_id, u.name AS user_name
FROM auth_events e
LEFT JOIN users u ON u.org_id = e.org_id AND u.id = e.user_id
WHERE e.org_id = @org_id
ORDER BY e.created_at DESC
LIMIT @max_rows;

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

-- The support access a company's admin allows (the console sees it).
-- name: GetSupportAccess :one
SELECT support_access_until FROM organizations WHERE id = @org_id;

-- name: SetSupportAccess :one
UPDATE organizations SET support_access_until = sqlc.narg('until')
WHERE id = @org_id
RETURNING support_access_until;
