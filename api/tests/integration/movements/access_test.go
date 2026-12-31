package movements_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestPermissions(t *testing.T) {
	e := newTestEnv(t)

	status, body := e.request(t, "operator", "POST", "/movements", e.movement("in", 1, e.siteB))
	if status != http.StatusForbidden || body["code"] != "site_not_allowed" {
		t.Fatalf("an operator at another site: expected 403, got %d %v", status, body)
	}

	adj := e.movement("adjustment", -1, e.siteA)
	adj["note"] = "count"
	status, body = e.request(t, "operator", "POST", "/movements", adj)
	if status != http.StatusForbidden || body["code"] != "forbidden" {
		t.Fatalf("an operator adjusting: expected 403, got %d %v", status, body)
	}

	// Without a user (dev mode with only X-Org-ID) nothing can be recorded.
	status, _ = e.request(t, "", "POST", "/movements", e.movement("in", 1, e.siteA))
	if status != http.StatusUnauthorized {
		t.Fatalf("without a user: expected 401, got %d", status)
	}
}

func TestProductOrSiteOfAnotherOrganization(t *testing.T) {
	e := newTestEnv(t)

	m := e.movement("in", 1, e.siteA)
	m["product_id"] = uuid.New()
	status, body := e.request(t, "admin", "POST", "/movements", m)
	if status != http.StatusBadRequest || body["code"] != "product_not_found" {
		t.Fatalf("expected product_not_found, got %d %v", status, body)
	}

	status, body = e.request(t, "admin", "POST", "/movements", e.movement("in", 1, uuid.New()))
	if status != http.StatusBadRequest || body["code"] != "site_not_found" {
		t.Fatalf("expected site_not_found, got %d %v", status, body)
	}
}
