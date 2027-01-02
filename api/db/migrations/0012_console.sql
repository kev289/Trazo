-- The platform console: Trazo's own admins (the people who run Trazo, not a
-- company's admins) create companies, suspend them and see how they use
-- Trazo, without seeing their inventory.
--
-- 1. organizations get a status (a suspended company cannot sign in), a plan
--    and support_access_until: until when the company's admin allows Trazo's
--    support to look at their account. Only they grant it.
-- 2. platform_admins and console_sessions: a separate table and a separate
--    session, so a company user can never become a platform admin and the
--    two cookies never mix.
-- 3. console_events: what the console did and who signed in to it.

-- +goose Up

ALTER TABLE organizations
    ADD COLUMN status               text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    ADD COLUMN suspended_at         timestamptz,
    ADD COLUMN plan                 text NOT NULL DEFAULT 'pilot' CHECK (plan IN ('pilot', 'monthly', 'on_premise')),
    ADD COLUMN support_access_until timestamptz;

CREATE TABLE platform_admins (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name          text        NOT NULL,
    email         text        NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash text        NOT NULL,
    active        boolean     NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE console_sessions (
    token_hash   bytea PRIMARY KEY,
    admin_id     uuid        NOT NULL REFERENCES platform_admins (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    ip           text,
    user_agent   text
);

CREATE INDEX console_sessions_admin ON console_sessions (admin_id);

CREATE TABLE console_events (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id   uuid REFERENCES platform_admins (id),
    email      text,
    org_id     uuid REFERENCES organizations (id),
    kind       text        NOT NULL CHECK (kind IN ('login_ok', 'login_failed', 'login_blocked', 'org_created', 'org_suspended',
                                                    'org_reactivated', 'plan_changed', 'admin_invited')),
    detail     text,
    ip         text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX console_events_created ON console_events (created_at DESC);

-- A company admin allows or takes back the support access.
ALTER TABLE auth_events DROP CONSTRAINT auth_events_kind_check;
ALTER TABLE auth_events ADD CONSTRAINT auth_events_kind_check
    CHECK (kind IN ('login_ok', 'login_failed', 'login_blocked', 'password_changed', 'logout_all', 'support_granted', 'support_revoked'));

-- +goose Down

DELETE FROM auth_events WHERE kind IN ('support_granted', 'support_revoked');
ALTER TABLE auth_events DROP CONSTRAINT auth_events_kind_check;
ALTER TABLE auth_events ADD CONSTRAINT auth_events_kind_check
    CHECK (kind IN ('login_ok', 'login_failed', 'login_blocked', 'password_changed', 'logout_all'));
DROP TABLE IF EXISTS console_events;
DROP TABLE IF EXISTS console_sessions;
DROP TABLE IF EXISTS platform_admins;
ALTER TABLE organizations
    DROP COLUMN IF EXISTS support_access_until,
    DROP COLUMN IF EXISTS plan,
    DROP COLUMN IF EXISTS suspended_at,
    DROP COLUMN IF EXISTS status;
