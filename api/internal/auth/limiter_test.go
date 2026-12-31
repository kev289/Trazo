package auth

import (
	"testing"
	"time"
)

// Test without a database: the clock is fake (now) so we do not wait 15 minutes.
func TestLimiter(t *testing.T) {
	clock := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	l := newLimiter(3, 10*time.Minute)
	l.now = func() time.Time { return clock }

	for i := 0; i < 3; i++ {
		if b, _ := l.blocked("ana@x.com"); b {
			t.Fatalf("blocked after %d failures, the max is 3", i)
		}
		l.fail("ana@x.com")
	}
	if b, wait := l.blocked("ana@x.com"); !b || wait != 10*time.Minute {
		t.Fatalf("expected a 10 min block, got blocked=%v wait=%v", b, wait)
	}
	if b, _ := l.blocked("other@x.com"); b {
		t.Fatal("one email must not block another")
	}

	clock = clock.Add(11 * time.Minute) // the window passes
	if b, _ := l.blocked("ana@x.com"); b {
		t.Fatal("the window is over, it should not be blocked anymore")
	}

	l.fail("ana@x.com")
	l.succeed("ana@x.com")
	if _, ok := l.failures["ana@x.com"]; ok {
		t.Fatal("a good login must clear the failures")
	}
}
