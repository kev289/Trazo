-- Queries of the shared rate limiter (internal/platform/ratelimit).

-- HitRateLimit counts one hit and returns how many the window has and how many
-- seconds are left of it. The window restarts when it is over. now() is the
-- database's clock, so every copy of the API agrees.
-- name: HitRateLimit :one
INSERT INTO rate_limits (bucket, key, window_start, hits)
VALUES (@bucket, @key, now(), 1)
ON CONFLICT (bucket, key) DO UPDATE SET
    hits = CASE WHEN rate_limits.window_start <= now() - make_interval(secs => @window_seconds::float8)
                THEN 1 ELSE rate_limits.hits + 1 END,
    window_start = CASE WHEN rate_limits.window_start <= now() - make_interval(secs => @window_seconds::float8)
                        THEN now() ELSE rate_limits.window_start END
RETURNING hits,
    extract(epoch FROM window_start + make_interval(secs => @window_seconds::float8) - now())::float8 AS seconds_left;

-- PeekRateLimit reads the window without counting (for "is it blocked?").
-- name: PeekRateLimit :one
SELECT hits,
    extract(epoch FROM window_start + make_interval(secs => @window_seconds::float8) - now())::float8 AS seconds_left
FROM rate_limits
WHERE bucket = @bucket AND key = @key
  AND window_start > now() - make_interval(secs => @window_seconds::float8);

-- name: ResetRateLimit :exec
DELETE FROM rate_limits WHERE bucket = @bucket AND key = @key;

-- name: SweepRateLimits :exec
DELETE FROM rate_limits WHERE window_start < now() - interval '1 day';
