-- Invitations: a company admin invites people by email instead of setting
-- their passwords. The invitation is a link with a random token; only the
-- token's SHA-256 is stored, as with the sessions. Whoever opens the link
-- picks their own name and password, and the user is created then.
--
-- Operators who only use a badge at the kiosk are still created directly.

-- +goose Up

CREATE TABLE invitations (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      uuid        NOT NULL REFERENCES organizations (id),
    email       text        NOT NULL CHECK (email = lower(email)),
    role        text        NOT NULL CHECK (role IN ('admin', 'operator')),
    site_id     uuid,
    token_hash  bytea       NOT NULL UNIQUE,
    created_by  uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    accepted_at timestamptz,
    user_id     uuid,
    revoked_at  timestamptz,
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id),
    FOREIGN KEY (org_id, created_by) REFERENCES users (org_id, id),
    FOREIGN KEY (org_id, user_id) REFERENCES users (org_id, id),
    -- The same rule as users: an operator always has a site.
    CONSTRAINT invitations_operator_site CHECK (role <> 'operator' OR site_id IS NOT NULL)
);

-- One pending invitation per email in all of Trazo (the email is unique in
-- all of Trazo too).
CREATE UNIQUE INDEX invitations_one_pending ON invitations (email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE INDEX invitations_org ON invitations (org_id, created_at DESC);

-- +goose Down

DROP TABLE IF EXISTS invitations;
