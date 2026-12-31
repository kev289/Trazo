package auth_test

import (
	"net/http"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestUserManagement(t *testing.T) {
	s := newTestServer(t)
	adminA, orgA, siteA := s.company(t, "Company A")
	adminB, _, siteB := s.company(t, "Company B")
	operatorEmail := testutil.NewEmail()

	var operatorID string
	t.Run("the admin creates an operator with a site", func(t *testing.T) {
		status, body := adminA.request("POST", "/users", map[string]any{
			"name": "Operator A", "email": operatorEmail, "password": password,
			"role": "operator", "site_id": siteA, "badge": "B-001",
		})
		expect(t, status, http.StatusCreated, body)
		if _, present := body["password_hash"]; present {
			t.Fatal("the response must not carry the hash")
		}
		operatorID = body["id"].(string)
	})

	t.Run("validations", func(t *testing.T) {
		cases := []struct {
			name   string
			body   map[string]any
			status int
			code   string
		}{
			{"operator without a site", map[string]any{"name": "X", "role": "operator", "badge": "B-9"}, 400, "invalid_input"},
			{"made-up role", map[string]any{"name": "X", "role": "boss", "email": testutil.NewEmail(), "password": password}, 400, "invalid_input"},
			{"admin without email", map[string]any{"name": "X", "role": "admin", "badge": "B-8"}, 400, "invalid_input"},
			{"email without password", map[string]any{"name": "X", "role": "admin", "email": testutil.NewEmail()}, 400, "invalid_input"},
			{"duplicate badge", map[string]any{"name": "X", "role": "operator", "site_id": siteA, "badge": "B-001"}, 409, "duplicate_badge"},
			{"duplicate email", map[string]any{"name": "X", "role": "operator", "site_id": siteA, "email": operatorEmail, "password": password}, 409, "email_in_use"},
			// The site exists, but it belongs to company B: the composite
			// foreign key (org_id, site_id) rejects it.
			{"site of another company", map[string]any{"name": "X", "role": "operator", "site_id": siteB, "badge": "B-7"}, 400, "site_not_found"},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				status, body := adminA.request("POST", "/users", c.body)
				expect(t, status, c.status, body)
				if body["code"] != c.code {
					t.Errorf("code %v, expected %q", body["code"], c.code)
				}
			})
		}
	})

	operator := s.newClient(t)
	t.Run("the operator signs in and sees their site", func(t *testing.T) {
		status, body := operator.request("POST", "/auth/login", map[string]any{"email": operatorEmail, "password": password})
		expect(t, status, http.StatusOK, body)
		if body["site"].(map[string]any)["id"] != siteA {
			t.Fatalf("unexpected site: %v", body["site"])
		}
	})

	t.Run("the operator does not manage users (403)", func(t *testing.T) {
		status, body := operator.request("GET", "/users", nil)
		expect(t, status, http.StatusForbidden, body)
	})

	t.Run("company B neither sees nor touches company A's users", func(t *testing.T) {
		status, body := adminB.request("GET", "/users", nil)
		expect(t, status, http.StatusOK, body)
		list := body["users"].([]any)
		if len(list) != 1 {
			t.Fatalf("B should only see its admin, it sees %d users", len(list))
		}
		status, body = adminB.request("POST", "/users/"+operatorID+"/deactivate", nil)
		expect(t, status, http.StatusNotFound, body)
	})

	t.Run("company B does not see company A's products", func(t *testing.T) {
		status, body := adminA.request("POST", "/products", map[string]any{"sku": "PAP-01", "name": "Letter ream", "unit": "unit"})
		expect(t, status, http.StatusCreated, body)
		productID := body["id"].(string)

		status, body = adminB.request("GET", "/products/"+productID, nil)
		expect(t, status, http.StatusNotFound, body)
		status, body = adminB.request("GET", "/products", nil)
		expect(t, status, http.StatusOK, body)
		if n := len(body["products"].([]any)); n != 0 {
			t.Fatalf("B sees %d products of A", n)
		}
		// Not even sending company A's header: with a session, the session rules.
		status, body = adminB.request("GET", "/products/"+productID, nil, "X-Org-ID", orgA)
		expect(t, status, http.StatusNotFound, body)
	})

	t.Run("the admin lists their company's users", func(t *testing.T) {
		status, body := adminA.request("GET", "/users", nil)
		expect(t, status, http.StatusOK, body)
		if n := len(body["users"].([]any)); n != 2 {
			t.Fatalf("expected 2 users (admin and operator), there are %d", n)
		}
	})

	t.Run("the admin does not deactivate themselves", func(t *testing.T) {
		_, me := adminA.request("GET", "/me", nil)
		myID := me["user"].(map[string]any)["id"].(string)
		status, body := adminA.request("POST", "/users/"+myID+"/deactivate", nil)
		expect(t, status, http.StatusBadRequest, body)
	})

	t.Run("deactivating locks the operator out at once", func(t *testing.T) {
		status, body := adminA.request("POST", "/users/"+operatorID+"/deactivate", nil)
		expect(t, status, http.StatusOK, body)
		if body["active"] != false {
			t.Fatalf("still active: %v", body)
		}
		// Their open session no longer works...
		status, body = operator.request("GET", "/me", nil)
		expect(t, status, http.StatusUnauthorized, body)
		// ...and they cannot sign in again (with the usual message).
		status, body = s.newClient(t).request("POST", "/auth/login", map[string]any{"email": operatorEmail, "password": password})
		expect(t, status, http.StatusUnauthorized, body)
		if body["code"] != "invalid_credentials" {
			t.Fatalf("code %v", body["code"])
		}
	})
}
