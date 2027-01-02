package ratelimit

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// Hitter is what the middleware needs of a Limiter (a fake one in tests).
type Hitter interface {
	Hit(ctx context.Context, rule Rule, key string) (Result, error)
}

// PerIP limits every request by the address it comes from. Over the limit it
// answers 429 "too_many_requests" with Retry-After. If Postgres fails, the
// request goes through: a broken counter must not take the API down.
func PerIP(h Hitter, rule Rule, ip func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := h.Hit(r.Context(), rule, ip(r))
		if err != nil {
			log.Printf("ratelimit: counting %s: %v", rule.Bucket, err)
		}
		if !res.Allowed {
			TooMany(w, res, "too_many_requests", "too many requests, wait a moment")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// TooMany writes the 429 answer with the seconds to wait.
func TooMany(w http.ResponseWriter, res Result, code, message string) {
	w.Header().Set("Retry-After", strconv.Itoa(int(res.RetryAfter.Seconds()+0.999)))
	httpjson.WriteError(w, http.StatusTooManyRequests, code, message)
}
