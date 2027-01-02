-- Queries of the platform console (internal/console). None of them reads a
-- company's inventory: only the company, its sites and people, and how much
-- it is used.

-- name: ConsoleCredentials :one
SELECT id, password_hash, active FROM platform_admins WHERE email = @email;

-- name: UpsertPlatformAdmin :one
INSERT INTO platform_admins (name, email, password_hash)
VALUES (@name, @email, @password_hash)
ON CONFLICT (email) DO UPDATE SET name = excluded.name, password_hash = excluded.password_hash, active = true
RETURNING id;

-- name: CreateConsoleSession :exec
INSERT INTO console_sessions (token_hash, admin_id, expires_at, ip, user_agent)
VALUES (@token_hash, @admin_id, @expires_at, @ip, @user_agent);

-- name: GetConsoleSession :one
SELECT a.id, a.name, a.email, s.last_seen_at
FROM console_sessions s
JOIN platform_admins a ON a.id = s.admin_id
WHERE s.token_hash = @token_hash AND s.expires_at > now() AND a.active;

-- name: RenewConsoleSession :exec
UPDATE console_sessions
SET last_seen_at = now(),
    expires_at = least(now() + make_interval(secs => @idle_seconds::float8),
                       created_at + make_interval(secs => @max_seconds::float8))
WHERE token_hash = @token_hash;

-- name: DeleteConsoleSession :exec
DELETE FROM console_sessions WHERE token_hash = @token_hash;

-- name: DeleteExpiredConsoleSessions :exec
DELETE FROM console_sessions WHERE expires_at <= now();

-- name: InsertConsoleEvent :exec
INSERT INTO console_events (admin_id, email, org_id, kind, detail, ip)
VALUES (@admin_id, @email, @org_id, @kind, @detail, @ip);

-- name: ListConsoleEvents :many
SELECT e.id, e.kind, e.email, e.detail, e.ip, e.created_at, a.name AS admin_name, o.name AS org_name, e.org_id
FROM console_events e
LEFT JOIN platform_admins a ON a.id = e.admin_id
LEFT JOIN organizations o ON o.id = e.org_id
ORDER BY e.created_at DESC
LIMIT @max_rows;

-- Every company with its counts and its last use (a session used or a
-- sign-in; 'epoch' when never, which the Go code turns into null), newest
-- companies first.
-- name: ListConsoleOrgs :many
SELECT o.id, o.name, o.status, o.plan, o.created_at, o.suspended_at, o.support_access_until,
       (SELECT count(*) FROM users u WHERE u.org_id = o.id AND u.active)::int AS users,
       (SELECT count(*) FROM sites s WHERE s.org_id = o.id AND s.active)::int AS sites,
       coalesce(greatest((SELECT max(last_seen_at) FROM sessions se WHERE se.org_id = o.id),
                         (SELECT max(created_at) FROM auth_events ae WHERE ae.org_id = o.id AND ae.kind = 'login_ok')),
                'epoch')::timestamptz AS last_used_at
FROM organizations o
ORDER BY o.created_at DESC;

-- name: GetConsoleOrg :one
SELECT o.id, o.name, o.status, o.plan, o.created_at, o.suspended_at, o.support_access_until,
       (SELECT count(*) FROM users u WHERE u.org_id = o.id AND u.active)::int AS users,
       (SELECT count(*) FROM sites s WHERE s.org_id = o.id AND s.active)::int AS sites,
       coalesce(greatest((SELECT max(last_seen_at) FROM sessions se WHERE se.org_id = o.id),
                         (SELECT max(created_at) FROM auth_events ae WHERE ae.org_id = o.id AND ae.kind = 'login_ok')),
                'epoch')::timestamptz AS last_used_at
FROM organizations o
WHERE o.id = @id;

-- The company's admins, with their last sign-in, to know who to call.
-- name: ListConsoleOrgAdmins :many
SELECT u.id, u.name, u.email, u.active,
       coalesce((SELECT max(created_at) FROM auth_events ae WHERE ae.org_id = u.org_id AND ae.user_id = u.id AND ae.kind = 'login_ok'),
                'epoch')::timestamptz AS last_sign_in
FROM users u
WHERE u.org_id = @org_id AND u.role = 'admin'
ORDER BY u.name;

-- name: ListConsoleOrgSites :many
SELECT id, name, active FROM sites WHERE org_id = @org_id ORDER BY name COLLATE natural_sort;

-- name: ListConsoleOrgInvitations :many
SELECT id, email, role, created_at, expires_at
FROM invitations
WHERE org_id = @org_id AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()
ORDER BY created_at DESC;

-- name: SetOrgStatus :execrows
UPDATE organizations
SET status = @status, suspended_at = CASE WHEN @status = 'suspended' THEN now() ELSE NULL END
WHERE id = @id AND status <> @status;

-- name: DeleteOrgSessions :exec
DELETE FROM sessions WHERE org_id = @org_id;

-- name: SetOrgPlan :execrows
UPDATE organizations SET plan = @plan WHERE id = @id;

-- name: CreateConsoleOrg :one
INSERT INTO organizations (name, plan) VALUES (@name, @plan) RETURNING id;
