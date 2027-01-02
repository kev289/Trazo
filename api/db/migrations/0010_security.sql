-- Security hardening (roadmap step 3):
--
-- 1. rate_limits: the counters of every limit (requests per IP, failed logins
--    per email and per IP...), in Postgres so several copies of the API share
--    them and a restart does not reset them. One row per bucket + key, with a
--    fixed window: when the window is over, the next hit starts from 1.
--
-- 2. Sessions that expire when they are not used: last_seen_at moves forward
--    while the session is used (at most once an hour, so a request does not
--    always write), and expires_at moves with it, up to a hard limit counted
--    from created_at. The session keeps where it was opened from.
--
-- 3. auth_events: who signed in, when, from where, and whether it worked.
--    Also password changes and "sign out everywhere". A failed login for an
--    email that has no account has no organization.

-- +goose Up

CREATE TABLE rate_limits (
    bucket       text        NOT NULL,
    key          text        NOT NULL,
    window_start timestamptz NOT NULL,
    hits         integer     NOT NULL,
    PRIMARY KEY (bucket, key)
);

-- The sweep deletes the windows that ended long ago.
CREATE INDEX rate_limits_window ON rate_limits (window_start);

ALTER TABLE sessions
    ADD COLUMN last_seen_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN ip           text,
    ADD COLUMN user_agent   text;

CREATE TABLE auth_events (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid REFERENCES organizations (id),
    user_id    uuid,
    email      text,
    kind       text        NOT NULL CHECK (kind IN ('login_ok', 'login_failed', 'login_blocked', 'password_changed', 'logout_all')),
    ip         text,
    user_agent text,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, user_id) REFERENCES users (org_id, id)
);

CREATE INDEX auth_events_org ON auth_events (org_id, created_at DESC);

-- +goose Down

DROP TABLE IF EXISTS auth_events;
ALTER TABLE sessions
    DROP COLUMN IF EXISTS user_agent,
    DROP COLUMN IF EXISTS ip,
    DROP COLUMN IF EXISTS last_seen_at;
DROP TABLE IF EXISTS rate_limits;
