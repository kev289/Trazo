package invitations_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestInviteAndAccept(t *testing.T) {
	e := newTestEnv(t, false)
	email := testutil.NewEmail()
	inv, token := e.invite(t, map[string]any{"email": "  " + email + " ", "role": "operator", "site_id": e.site})
	if inv["email"] != email || inv["site_name"] != "Consultorio 1" || inv["created_by_name"] != "Ana" {
		t.Fatalf("unexpected invitation: %v", inv)
	}

	guest := e.newClient(t)
	status, preview := guest.request("GET", "/auth/invitations/"+token, nil)
	testutil.ExpectStatus(t, status, http.StatusOK, preview)
	if preview["company"] != "Clínica Demo" || preview["email"] != email || preview["role"] != "operator" {
		t.Fatalf("unexpected preview: %v", preview)
	}

	status, body := guest.request("POST", "/auth/invitations/"+token+"/accept", map[string]any{"name": "Pedro", "password": "short"})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)

	status, profile := guest.request("POST", "/auth/invitations/"+token+"/accept", map[string]any{"name": "Pedro", "password": password})
	testutil.ExpectStatus(t, status, http.StatusCreated, profile)
	if profile["user"].(map[string]any)["role"] != "operator" || profile["site"].(map[string]any)["name"] != "Consultorio 1" {
		t.Fatalf("unexpected profile: %v", profile)
	}
	// The session is open, and the new user signs in with their own password.
	status, body = guest.request("GET", "/me", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	status, body = e.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": password})
	testutil.ExpectStatus(t, status, http.StatusOK, body)

	// The link works once, and the invitation leaves the pending list.
	status, body = e.newClient(t).request("POST", "/auth/invitations/"+token+"/accept", map[string]any{"name": "Otro", "password": password})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	testutil.ExpectCode(t, body, "invitation_unusable")
	status, list := e.admin.request("GET", "/invitations", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, list)
	if len(list["invitations"].([]any)) != 0 {
		t.Fatalf("nothing is pending: %v", list)
	}
}

func TestTwoClicksMakeOneUser(t *testing.T) {
	e := newTestEnv(t, false)
	email := testutil.NewEmail()
	_, token := e.invite(t, map[string]any{"email": email, "role": "admin"})
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			e.newClient(t).request("POST", "/auth/invitations/"+token+"/accept", map[string]any{"name": "Pedro", "password": password})
		})
	}
	wg.Wait()
	if n := e.userCount(t, email); n != 1 {
		t.Fatalf("one user, got %d", n)
	}
}

func TestInvitationRules(t *testing.T) {
	e := newTestEnv(t, false)
	email := testutil.NewEmail()
	e.invite(t, map[string]any{"email": email, "role": "admin"})

	cases := []struct {
		name string
		body map[string]any
		want int
		code string
	}{
		{"an email already invited", map[string]any{"email": email, "role": "admin"}, http.StatusConflict, "invitation_pending"},
		{"an empty email", map[string]any{"email": "", "role": "admin"}, http.StatusBadRequest, "invalid_input"},
		{"an operator without a site", map[string]any{"email": testutil.NewEmail(), "role": "operator"}, http.StatusBadRequest, "invalid_input"},
		{"a role that does not exist", map[string]any{"email": testutil.NewEmail(), "role": "boss"}, http.StatusBadRequest, "invalid_input"},
	}
	for _, c := range cases {
		status, body := e.admin.request("POST", "/invitations", c.body)
		testutil.ExpectStatus(t, status, c.want, body)
		testutil.ExpectCode(t, body, c.code)
	}

	// The admin's own email already has an account.
	var adminEmail string
	e.pool.QueryRow(t.Context(), `SELECT email FROM users WHERE org_id = $1 AND role = 'admin'`, e.orgID).Scan(&adminEmail)
	status, body := e.admin.request("POST", "/invitations", map[string]any{"email": adminEmail, "role": "admin"})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "email_in_use")
}

func TestRevokedAndExpiredLinksAreNoGood(t *testing.T) {
	e := newTestEnv(t, false)
	email := testutil.NewEmail()
	inv, token := e.invite(t, map[string]any{"email": email, "role": "admin"})
	status, body := e.admin.request("DELETE", "/invitations/"+inv["id"].(string), nil)
	testutil.ExpectStatus(t, status, http.StatusNoContent, body)
	status, body = e.newClient(t).request("GET", "/auth/invitations/"+token, nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)

	// Revoked, the email can be invited again. If that one expires, a new one
	// can be made too.
	inv, token = e.invite(t, map[string]any{"email": email, "role": "admin"})
	testutil.Exec(t, e.pool, `UPDATE invitations SET expires_at = now() - interval '1 minute' WHERE id = $1`, inv["id"])
	status, body = e.newClient(t).request("POST", "/auth/invitations/"+token+"/accept", map[string]any{"name": "Pedro", "password": password})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	e.invite(t, map[string]any{"email": email, "role": "admin"})

	status, body = e.newClient(t).request("GET", "/auth/invitations/not-a-token", nil)
	testutil.ExpectCode(t, body, "invitation_unusable")
}

func TestOnlyAdminsInvite(t *testing.T) {
	e := newTestEnv(t, false)
	email := testutil.NewEmail()
	_, token := e.invite(t, map[string]any{"email": email, "role": "operator", "site_id": e.site})
	op := e.newClient(t)
	op.request("POST", "/auth/invitations/"+token+"/accept", map[string]any{"name": "Pedro", "password": password})
	status, body := op.request("POST", "/invitations", map[string]any{"email": testutil.NewEmail(), "role": "admin"})
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
	status, body = op.request("GET", "/invitations", nil)
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
}

func TestSignupCanBeClosed(t *testing.T) {
	for _, open := range []bool{false, true} {
		e := newTestEnv(t, open)
		c := e.newClient(t)
		status, cfg := c.request("GET", "/auth/config", nil)
		testutil.ExpectStatus(t, status, http.StatusOK, cfg)
		if cfg["signup_enabled"] != open {
			t.Fatalf("config: %v", cfg)
		}
		status, body := c.request("POST", "/auth/signup", map[string]any{"company": "X", "name": "Y", "email": "bad", "password": password})
		if open {
			testutil.ExpectStatus(t, status, http.StatusBadRequest, body) // open: it reaches the validation
		} else {
			testutil.ExpectStatus(t, status, http.StatusForbidden, body)
			testutil.ExpectCode(t, body, "signup_closed")
		}
	}
}
