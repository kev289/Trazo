package auth_test

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestSignupLoginLogout(t *testing.T) {
	s := newTestServer(t)
	admin, orgID, _ := s.company(t, "Test Hardware Store")

	t.Run("sign-up leaves the session started", func(t *testing.T) {
		status, body := admin.request("GET", "/me", nil)
		expect(t, status, http.StatusOK, body)
		u := body["user"].(map[string]any)
		if u["role"] != "admin" || body["organization"].(map[string]any)["id"] != orgID {
			t.Fatalf("unexpected profile: %v", body)
		}
		if body["site"] != nil {
			t.Fatalf("the sign-up admin sees every site, site should be null: %v", body["site"])
		}
	})

	t.Run("the password is stored as a bcrypt hash", func(t *testing.T) {
		var hash string
		err := s.pool.QueryRow(context.Background(),
			`SELECT password_hash FROM users WHERE org_id = $1`, orgID).Scan(&hash)
		if err != nil {
			t.Fatal(err)
		}
		if hash == password || len(hash) < 50 || hash[:4] != "$2a$" {
			t.Fatalf("does not look like a bcrypt hash: %q", hash)
		}
	})

	t.Run("logout ends the session", func(t *testing.T) {
		status, body := admin.request("POST", "/auth/logout", nil)
		expect(t, status, http.StatusNoContent, body)
		status, body = admin.request("GET", "/me", nil)
		expect(t, status, http.StatusUnauthorized, body)
	})

	t.Run("sign-up with invalid input", func(t *testing.T) {
		status, body := s.newClient(t).request("POST", "/auth/signup", map[string]any{
			"company": " ", "name": "Ana", "email": "not-an-email", "password": "short",
		})
		expect(t, status, http.StatusBadRequest, body)
		details := body["details"].(map[string]any)
		for _, field := range []string{"company", "email", "password"} {
			if details[field] == nil {
				t.Errorf("missing the error for %q: %v", field, details)
			}
		}
	})
}

func TestLogin(t *testing.T) {
	s := newTestServer(t)
	c := s.newClient(t)
	email := testutil.NewEmail()
	status, body := c.request("POST", "/auth/signup", map[string]any{
		"company": "Test Barbershop", "name": "Owner", "email": email, "password": password,
	})
	expect(t, status, http.StatusCreated, body)
	orgID := body["organization"].(map[string]any)["id"].(string)
	testutil.DeleteOrgsOnCleanup(t, s.pool, orgID)

	t.Run("an email with uppercase and spaces still gets in", func(t *testing.T) {
		status, body := s.newClient(t).request("POST", "/auth/login", map[string]any{
			"email": "  " + bytesUpper(email) + " ", "password": password,
		})
		expect(t, status, http.StatusOK, body)
	})

	t.Run("unknown email and wrong password give the same error", func(t *testing.T) {
		s1, b1 := s.newClient(t).request("POST", "/auth/login", map[string]any{"email": testutil.NewEmail(), "password": password})
		s2, b2 := s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": "another-bad-password"})
		expect(t, s1, http.StatusUnauthorized, b1)
		expect(t, s2, http.StatusUnauthorized, b2)
		if b1["message"] != b2["message"] || b1["code"] != b2["code"] {
			t.Fatalf("the messages reveal whether the email exists: %v vs %v", b1, b2)
		}
	})

	t.Run("duplicate email at sign-up", func(t *testing.T) {
		status, body := s.newClient(t).request("POST", "/auth/signup", map[string]any{
			"company": "Other", "name": "X", "email": email, "password": password,
		})
		expect(t, status, http.StatusConflict, body)
		var n int
		s.pool.QueryRow(context.Background(), `SELECT count(*) FROM organizations WHERE name = 'Other' AND NOT EXISTS (SELECT 1 FROM users u WHERE u.org_id = organizations.id)`).Scan(&n)
		if n != 0 {
			t.Fatal("the transaction was not rolled back: an organization without users was left")
		}
	})

	t.Run("blocked after 5 failed attempts", func(t *testing.T) {
		// There was already 1 failure above (wrong password). 4 more make 5.
		for i := 0; i < 4; i++ {
			status, body := s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": "bad-bad-bad"})
			expect(t, status, http.StatusUnauthorized, body)
		}
		// Now not even with the right password.
		status, body := s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": password})
		expect(t, status, http.StatusTooManyRequests, body)
	})
}

func bytesUpper(s string) string { return string(bytes.ToUpper([]byte(s))) }
