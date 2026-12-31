package sites_test

import (
	"net/http"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestSitesCreateAndRename(t *testing.T) {
	e := newTestEnv(t)

	status, created := e.request(t, "admin", "POST", "/sites", map[string]any{"name": " Site 10 "})
	testutil.ExpectStatus(t, status, http.StatusCreated, created)
	if created["name"] != "Site 10" || created["active"] != true {
		t.Fatalf("unexpected site: %v", created)
	}
	status, body := e.request(t, "admin", "POST", "/sites", map[string]any{"name": "Site 2"})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)

	// Natural order: "Main warehouse", "Site 2", "Site 10"
	_, list := e.request(t, "operator", "GET", "/sites", nil)
	if names := siteNames(list); len(names) != 3 || names[1] != "Site 2" || names[2] != "Site 10" {
		t.Fatalf("expected natural order, got %v", names)
	}

	// Duplicate name and empty name
	status, body = e.request(t, "admin", "POST", "/sites", map[string]any{"name": "Site 2"})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "duplicate_site")
	status, body = e.request(t, "admin", "POST", "/sites", map[string]any{"name": "  "})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)

	// Rename
	id := created["id"].(string)
	status, body = e.request(t, "admin", "PUT", "/sites/"+id, map[string]any{"name": "North plant"})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["name"] != "North plant" {
		t.Fatalf("unexpected rename: %v", body)
	}

	// An operator cannot manage sites
	status, body = e.request(t, "operator", "POST", "/sites", map[string]any{"name": "Mine"})
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
	status, body = e.request(t, "operator", "POST", "/sites/"+id+"/deactivate", nil)
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
}

func TestSitesOfAnotherOrganizationAreInvisible(t *testing.T) {
	a := newTestEnv(t)
	b := newTestEnv(t)
	for _, path := range []string{"/sites/" + a.main.String() + "/deactivate", "/sites/" + a.main.String() + "/activate"} {
		status, body := b.request(t, "admin", "POST", path, nil)
		testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	}
	status, body := b.request(t, "admin", "PUT", "/sites/"+a.main.String(), map[string]any{"name": "Stolen"})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
}
