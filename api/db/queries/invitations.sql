-- Queries of the invitations (internal/invitations).

-- name: EmailHasUser :one
SELECT EXISTS (SELECT 1 FROM users WHERE email = @email);

-- An invitation that expired without being used no longer blocks the email.
-- name: ExpirePendingInvitation :exec
UPDATE invitations SET revoked_at = now()
WHERE email = @email AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at <= now();

-- name: InsertInvitation :one
INSERT INTO invitations (org_id, email, role, site_id, token_hash, created_by, expires_at)
VALUES (@org_id, @email, @role, @site_id, @token_hash, @created_by, @expires_at)
RETURNING id;

-- name: ListPendingInvitations :many
SELECT i.id, i.email, i.role, i.site_id, s.name AS site_name, i.created_at, i.expires_at, u.name AS created_by_name
FROM invitations i
LEFT JOIN sites s ON s.org_id = i.org_id AND s.id = i.site_id
LEFT JOIN users u ON u.org_id = i.org_id AND u.id = i.created_by
WHERE i.org_id = @org_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
ORDER BY i.created_at DESC;

-- name: GetInvitation :one
SELECT i.id, i.email, i.role, i.site_id, s.name AS site_name, i.created_at, i.expires_at, u.name AS created_by_name
FROM invitations i
LEFT JOIN sites s ON s.org_id = i.org_id AND s.id = i.site_id
LEFT JOIN users u ON u.org_id = i.org_id AND u.id = i.created_by
WHERE i.org_id = @org_id AND i.id = @id;

-- name: RevokeInvitation :execrows
UPDATE invitations SET revoked_at = now()
WHERE org_id = @org_id AND id = @id AND accepted_at IS NULL AND revoked_at IS NULL;

-- What the person who opens the link sees: the company, the email and the role.
-- name: InvitationByToken :one
SELECT i.id, i.org_id, i.email, i.role, i.site_id, i.expires_at, i.accepted_at, i.revoked_at,
       o.name AS org_name, o.status AS org_status, s.name AS site_name
FROM invitations i
JOIN organizations o ON o.id = i.org_id
LEFT JOIN sites s ON s.org_id = i.org_id AND s.id = i.site_id
WHERE i.token_hash = @token_hash;

-- name: LockInvitationByToken :one
SELECT i.id, i.org_id, i.email, i.role, i.site_id, i.expires_at, i.accepted_at, i.revoked_at, o.status AS org_status
FROM invitations i
JOIN organizations o ON o.id = i.org_id
WHERE i.token_hash = @token_hash
FOR UPDATE OF i;

-- name: MarkInvitationAccepted :exec
UPDATE invitations SET accepted_at = now(), user_id = @user_id
WHERE id = @id;
