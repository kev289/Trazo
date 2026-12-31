-- Authentication: user credentials and sessions.
--
-- Decisions (more detail in docs/specification.md, decisions section):
--
-- 1. The email is unique across ALL of Trazo, not per organization. That way
--    the login is just email + password, with no "company code". The cost: a
--    person who works at two companies needs two emails.
--
-- 2. The password is never stored: its bcrypt hash is (the salt is inside it).
--
-- 3. Server-side sessions: the cookie carries a random token, and only the
--    SHA-256 hash of that token is stored here. If someone steals a copy of
--    the database, they cannot use the sessions, because they do not have the
--    original tokens.
--
-- 4. Users are never deleted, they are deactivated (active = false). Their
--    movements keep pointing to them and the history stays complete.

-- +goose Up

ALTER TABLE users
    ADD COLUMN email         text,
    ADD COLUMN password_hash text,
    ADD COLUMN active        boolean NOT NULL DEFAULT true,
    -- The code stores the email in lowercase; the database requires it so that
    -- "Ana@x.com" and "ana@x.com" are not two different accounts.
    ADD CONSTRAINT users_email_lowercase CHECK (email = lower(email)),
    ADD CONSTRAINT users_email_unique UNIQUE (email),
    -- Email and password go together: either both are there or neither is.
    -- An operator without email can only get in with a badge at the kiosk.
    ADD CONSTRAINT users_email_with_password CHECK ((email IS NULL) = (password_hash IS NULL)),
    -- An admin always signs in with email and password.
    ADD CONSTRAINT users_admin_has_email CHECK (role <> 'admin' OR email IS NOT NULL);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,        -- SHA-256 of the token in the cookie
    org_id     uuid NOT NULL REFERENCES organizations (id),
    user_id    uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    -- Composite key (idea 2 of migration 0002): the session and its user
    -- always belong to the same organization.
    FOREIGN KEY (org_id, user_id) REFERENCES users (org_id, id)
);

-- Delete a user's sessions (when deactivating them) and clean up expired ones.
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expires ON sessions (expires_at);

-- +goose Down

DROP TABLE IF EXISTS sessions;
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_admin_has_email,
    DROP CONSTRAINT IF EXISTS users_email_with_password,
    DROP CONSTRAINT IF EXISTS users_email_unique,
    DROP CONSTRAINT IF EXISTS users_email_lowercase,
    DROP COLUMN IF EXISTS active,
    DROP COLUMN IF EXISTS password_hash,
    DROP COLUMN IF EXISTS email;
