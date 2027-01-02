package ratelimit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fake struct {
	res Result
	err error
	key string
}

func (f *fake) Hit(_ context.Context, _ Rule, key string) (Result, error) {
	f.key = key
	return f.res, f.err
}

func TestPerIP(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	ip := func(*http.Request) string { return "203.0.113.7" }
	rule := Rule{Bucket: "api_ip", Max: 1, Window: time.Minute}

	f := &fake{res: Result{Allowed: true}}
	rec := httptest.NewRecorder()
	PerIP(f, rule, ip, ok).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusTeapot || f.key != "203.0.113.7" {
		t.Fatalf("allowed: %d %q", rec.Code, f.key)
	}

	f.res = Result{Allowed: false, RetryAfter: 1500 * time.Millisecond}
	rec = httptest.NewRecorder()
	PerIP(f, rule, ip, ok).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "2" {
		t.Fatalf("blocked: %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}

	// A broken counter lets the request through.
	f.res, f.err = Result{Allowed: true}, errors.New("db down")
	rec = httptest.NewRecorder()
	PerIP(f, rule, ip, ok).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusTeapot {
		t.Fatalf("db down: %d", rec.Code)
	}
}

func TestResult(t *testing.T) {
	rule := Rule{Max: 3}
	if r := result(rule, 3, 10); !r.Allowed || r.RetryAfter != 0 {
		t.Fatalf("the 3rd of 3 is allowed: %+v", r)
	}
	if r := result(rule, 4, 0.2); r.Allowed || r.RetryAfter != time.Second {
		t.Fatalf("over the limit waits at least 1 s: %+v", r)
	}
}
