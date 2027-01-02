package console_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestTheConsoleHasItsOwnSession(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.console.request("GET", "/console/me", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["name"] != "Kevin" {
		t.Fatalf("unexpected admin: %v", body)
	}

	status, body = e.newClient(t).request("POST", "/console/auth/login", map[string]any{"email": e.adminEmail, "password": "wrong-wrong"})
	testutil.ExpectStatus(t, status, http.StatusUnauthorized, body)

	// A company's admin, signed in to their company, does not get into the console.
	_, companyAdmin, _ := e.company(t, "Odontología Demo")
	for _, path := range []string{"/console/me", "/console/orgs", "/console/events"} {
		status, body := companyAdmin.request("GET", path, nil)
		testutil.ExpectStatus(t, status, http.StatusUnauthorized, body)
	}

	status, body = e.console.request("POST", "/console/auth/logout", nil)
	testutil.ExpectStatus(t, status, http.StatusNoContent, body)
	status, body = e.console.request("GET", "/console/me", nil)
	testutil.ExpectStatus(t, status, http.StatusUnauthorized, body)
}

func TestCreatingACompany(t *testing.T) {
	e := newTestEnv(t)
	orgID, admin, email := e.company(t, "Taller Demo")

	status, body := admin.request("GET", "/me", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["user"].(map[string]any)["role"] != "admin" || body["organization"].(map[string]any)["name"] != "Taller Demo" {
		t.Fatalf("the invited person is the company's admin: %v", body)
	}

	status, body = e.console.request("GET", "/console/orgs/"+orgID, nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["plan"] != "pilot" || body["status"] != "active" || body["users"] != 1.0 || body["sites"] != 1.0 || body["last_used_at"] == nil {
		t.Fatalf("unexpected company: %v", body)
	}
	admins := body["admins"].([]any)
	if len(admins) != 1 || admins[0].(map[string]any)["email"] != email || admins[0].(map[string]any)["last_sign_in"] == nil {
		t.Fatalf("unexpected admins: %v", admins)
	}
	if body["site_list"].([]any)[0].(map[string]any)["name"] != "Sede norte" {
		t.Fatalf("unexpected sites: %v", body["site_list"])
	}

	status, list := e.console.request("GET", "/console/orgs", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, list)
	found := false
	for _, o := range list["organizations"].([]any) {
		if o.(map[string]any)["id"] == orgID {
			found = true
		}
	}
	if !found {
		t.Fatal("the company is in the list")
	}

	status, events := e.console.request("GET", "/console/events", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, events)
	if !strings.Contains(stringify(events), "org_created") {
		t.Fatalf("the creation is logged: %v", events)
	}
}

func TestACompanyIsNotLeftHalfMade(t *testing.T) {
	e := newTestEnv(t)
	_, _, taken := e.company(t, "Primera")
	status, body := e.console.request("POST", "/console/orgs", map[string]any{"company": "Segunda con correo usado", "admin_email": taken})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "email_in_use")
	var n int
	e.pool.QueryRow(context.Background(), `SELECT count(*) FROM organizations WHERE name = 'Segunda con correo usado'`).Scan(&n)
	if n != 0 {
		t.Fatal("the company must not be created without its admin")
	}
	status, body = e.console.request("POST", "/console/orgs", map[string]any{"company": "", "admin_email": "nope", "plan": "gold"})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	if len(body["details"].(map[string]any)) != 3 {
		t.Fatalf("company, email and plan: %v", body)
	}
}

func TestSuspendingACompany(t *testing.T) {
	e := newTestEnv(t)
	orgID, admin, email := e.company(t, "Barbería Demo")
	// A second admin invited from the console, still pending.
	status, inv := e.console.request("POST", "/console/orgs/"+orgID+"/admins", map[string]any{"email": testutil.NewEmail()})
	testutil.ExpectStatus(t, status, http.StatusCreated, inv)
	token := strings.TrimPrefix(inv["link"].(string), "https://app.example.com/invite/")

	status, body := e.console.request("POST", "/console/orgs/"+orgID+"/suspend", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["status"] != "suspended" || body["suspended_at"] == nil {
		t.Fatalf("unexpected company: %v", body)
	}
	// Its people are out, cannot sign in, and its links are no good.
	status, body = admin.request("GET", "/me", nil)
	testutil.ExpectStatus(t, status, http.StatusUnauthorized, body)
	status, body = e.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": password})
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
	testutil.ExpectCode(t, body, "organization_suspended")
	status, body = e.newClient(t).request("GET", "/auth/invitations/"+token, nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	// A wrong password still gets the usual answer: suspended says nothing to strangers.
	status, body = e.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": "wrong-wrong"})
	testutil.ExpectCode(t, body, "invalid_credentials")

	status, body = e.console.request("POST", "/console/orgs/"+orgID+"/suspend", nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)

	status, body = e.console.request("POST", "/console/orgs/"+orgID+"/reactivate", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	status, body = e.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": password})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
}

func TestPlans(t *testing.T) {
	e := newTestEnv(t)
	orgID, _, _ := e.company(t, "Plan Demo")
	status, body := e.console.request("PUT", "/console/orgs/"+orgID+"/plan", map[string]any{"plan": "monthly"})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["plan"] != "monthly" {
		t.Fatalf("unexpected plan: %v", body)
	}
	status, body = e.console.request("PUT", "/console/orgs/"+orgID+"/plan", map[string]any{"plan": "gold"})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	status, body = e.console.request("PUT", "/console/orgs/00000000-0000-4000-8000-000000000000/plan", map[string]any{"plan": "pilot"})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
}

func TestOnlyTheCompanyAllowsSupport(t *testing.T) {
	e := newTestEnv(t)
	orgID, admin, _ := e.company(t, "Soporte Demo")
	status, body := admin.request("GET", "/organization/support", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["until"] != nil {
		t.Fatalf("no support access by default: %v", body)
	}
	status, body = admin.request("PUT", "/organization/support", map[string]any{"days": 7})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["until"] == nil {
		t.Fatalf("allowed for 7 days: %v", body)
	}
	status, org := e.console.request("GET", "/console/orgs/"+orgID, nil)
	testutil.ExpectStatus(t, status, http.StatusOK, org)
	if org["support_access_until"] == nil {
		t.Fatalf("the console sees the permission: %v", org)
	}
	status, body = admin.request("PUT", "/organization/support", map[string]any{"days": 31})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	status, body = admin.request("PUT", "/organization/support", map[string]any{"days": 0})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	_, org = e.console.request("GET", "/console/orgs/"+orgID, nil)
	if org["support_access_until"] != nil {
		t.Fatalf("taken back: %v", org)
	}
	// Both changes are in the company's own sign-in log.
	status, log := admin.request("GET", "/security/events", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, log)
	if s := stringify(log); !strings.Contains(s, "support_granted") || !strings.Contains(s, "support_revoked") {
		t.Fatalf("unexpected log: %v", log)
	}
}

func stringify(v any) string {
	var b strings.Builder
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, y := range x {
				walk(y)
			}
		case []any:
			for _, y := range x {
				walk(y)
			}
		case string:
			b.WriteString(x + " ")
		}
	}
	walk(v)
	return b.String()
}
