package auth_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

// twoDevices signs up a company and signs the same admin in on a second device.
func (s *testServer) twoDevices(t *testing.T) (laptop, phone *client, email, orgID string) {
	t.Helper()
	laptop = s.newClient(t)
	email = testutil.NewEmail()
	status, body := laptop.request("POST", "/auth/signup", map[string]any{"company": "Sec Co", "name": "Ana", "email": email, "password": password})
	expect(t, status, http.StatusCreated, body)
	orgID = body["organization"].(map[string]any)["id"].(string)
	testutil.DeleteOrgsOnCleanup(t, s.pool, orgID)
	phone = s.newClient(t)
	status, body = phone.request("POST", "/auth/login", map[string]any{"email": email, "password": password})
	expect(t, status, http.StatusOK, body)
	return laptop, phone, email, orgID
}

func TestChangingThePasswordClosesTheOtherSessions(t *testing.T) {
	s := newTestServer(t)
	laptop, phone, email, _ := s.twoDevices(t)

	status, body := laptop.request("POST", "/me/password", map[string]any{"current_password": "not-it-at-all", "new_password": "another-safe-pass"})
	expect(t, status, http.StatusBadRequest, body)
	if body["details"].(map[string]any)["current_password"] != "wrong_password" {
		t.Fatalf("unexpected error: %v", body)
	}
	status, body = laptop.request("POST", "/me/password", map[string]any{"current_password": password, "new_password": "short"})
	expect(t, status, http.StatusBadRequest, body)

	status, body = laptop.request("POST", "/me/password", map[string]any{"current_password": password, "new_password": "another-safe-pass"})
	expect(t, status, http.StatusNoContent, body)

	// The device that changed it stays in; the other one is out.
	status, body = laptop.request("GET", "/me", nil)
	expect(t, status, http.StatusOK, body)
	status, body = phone.request("GET", "/me", nil)
	expect(t, status, http.StatusUnauthorized, body)

	status, body = s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": password})
	expect(t, status, http.StatusUnauthorized, body)
	status, body = s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": "another-safe-pass"})
	expect(t, status, http.StatusOK, body)
}

func TestGuessingTheCurrentPasswordIsLimited(t *testing.T) {
	s := newTestServer(t)
	laptop, _, _, _ := s.twoDevices(t)
	for i := 0; i < 5; i++ {
		status, body := laptop.request("POST", "/me/password", map[string]any{"current_password": "guess-guess", "new_password": "another-safe-pass"})
		expect(t, status, http.StatusBadRequest, body)
	}
	status, body := laptop.request("POST", "/me/password", map[string]any{"current_password": password, "new_password": "another-safe-pass"})
	expect(t, status, http.StatusTooManyRequests, body)
}

func TestSignOutEverywhere(t *testing.T) {
	s := newTestServer(t)
	laptop, phone, _, _ := s.twoDevices(t)
	status, body := phone.request("POST", "/auth/logout-all", nil)
	expect(t, status, http.StatusNoContent, body)
	for _, c := range []*client{laptop, phone} {
		status, body := c.request("GET", "/me", nil)
		expect(t, status, http.StatusUnauthorized, body)
	}
}

func TestSessionsExpireWhenNotUsed(t *testing.T) {
	s := newTestServer(t)
	laptop, phone, _, orgID := s.twoDevices(t)
	ctx := context.Background()

	// The laptop was last used two hours ago and its session ends in a minute:
	// using it now moves the expiry seven days ahead, and renews the cookie.
	testutil.Exec(t, s.pool, `UPDATE sessions SET last_seen_at = now() - interval '2 hours', expires_at = now() + interval '1 minute'
		WHERE org_id = $1 AND ip = $2`, orgID, laptop.ip)
	status, body := laptop.request("GET", "/me", nil)
	expect(t, status, http.StatusOK, body)
	var left time.Duration
	var secs float64
	if err := s.pool.QueryRow(ctx, `SELECT extract(epoch FROM expires_at - now()) FROM sessions WHERE org_id = $1 AND ip = $2`, orgID, laptop.ip).Scan(&secs); err != nil {
		t.Fatal(err)
	}
	left = time.Duration(secs) * time.Second
	if left < 6*24*time.Hour {
		t.Fatalf("the session should have been renewed, it ends in %v", left)
	}
	u, _ := url.Parse(s.srv.URL)
	if cookies := laptop.http.Jar.Cookies(u); len(cookies) != 1 {
		t.Fatalf("the cookie should still be there: %v", cookies)
	}

	// Never more than 30 days from the login, used or not.
	testutil.Exec(t, s.pool, `UPDATE sessions SET created_at = now() - interval '29 days 23 hours', last_seen_at = now() - interval '2 hours'
		WHERE org_id = $1 AND ip = $2`, orgID, laptop.ip)
	laptop.request("GET", "/me", nil)
	if err := s.pool.QueryRow(ctx, `SELECT extract(epoch FROM expires_at - now()) FROM sessions WHERE org_id = $1 AND ip = $2`, orgID, laptop.ip).Scan(&secs); err != nil {
		t.Fatal(err)
	}
	if secs > 3600 {
		t.Fatalf("the hard limit should cap the renewal, it ends in %v s", secs)
	}

	// The phone has not been used for a week: it is out.
	testutil.Exec(t, s.pool, `UPDATE sessions SET expires_at = now() - interval '1 second' WHERE org_id = $1 AND ip = $2`, orgID, phone.ip)
	status, body = phone.request("GET", "/me", nil)
	expect(t, status, http.StatusUnauthorized, body)
}

func TestTheSignInLog(t *testing.T) {
	s := newTestServer(t)
	admin, _, email, _ := s.twoDevices(t)
	s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": "wrong-wrong"})

	status, body := admin.request("GET", "/security/events", nil)
	expect(t, status, http.StatusOK, body)
	events := body["events"].([]any)
	if len(events) != 2 {
		t.Fatalf("a login that worked and one that failed (sign-up is not logged): %v", events)
	}
	failed := events[0].(map[string]any)
	if failed["kind"] != "login_failed" || failed["email"] != email || failed["user_name"] != "Ana" || failed["ip"] == nil {
		t.Fatalf("unexpected event: %v", failed)
	}
	if events[1].(map[string]any)["kind"] != "login_ok" {
		t.Fatalf("unexpected event: %v", events[1])
	}

	// Operators do not see the log.
	status, body = admin.request("POST", "/users", map[string]any{"name": "Op", "role": "operator", "site_id": siteOf(t, s, admin), "email": testutil.NewEmail(), "password": password})
	expect(t, status, http.StatusCreated, body)
	op := s.newClient(t)
	status, _ = op.request("POST", "/auth/login", map[string]any{"email": body["email"], "password": password})
	expect(t, status, http.StatusOK, nil)
	status, body = op.request("GET", "/security/events", nil)
	expect(t, status, http.StatusForbidden, body)
}

func siteOf(t *testing.T, s *testServer, c *client) string {
	t.Helper()
	status, body := c.request("GET", "/me", nil)
	expect(t, status, http.StatusOK, body)
	var id string
	if err := s.pool.QueryRow(context.Background(), `SELECT id FROM sites WHERE org_id = $1`, body["organization"].(map[string]any)["id"]).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
