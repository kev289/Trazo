package categories_test

import (
	"net/http"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestCategoriesCRUD(t *testing.T) {
	e := newTestEnv(t)

	// Create (admin)
	status, created := e.request(t, "admin", "POST", "/categories", fasteners)
	testutil.ExpectStatus(t, status, http.StatusCreated, created)
	id := created["id"].(string)
	if n := len(created["attribute_schema"].([]any)); n != 3 {
		t.Fatalf("expected 3 fields, got %v", created)
	}

	// Same name again: 409
	status, body := e.request(t, "admin", "POST", "/categories", fasteners)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	if body["code"] != "duplicate_category" {
		t.Fatalf("expected duplicate_category, got %v", body)
	}

	// An invalid template: 400 with the exact row
	status, body = e.request(t, "admin", "POST", "/categories", map[string]any{
		"name":             "Broken",
		"attribute_schema": []map[string]any{{"key": "Head", "label": "Head", "type": "option"}},
	})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	details := body["details"].(map[string]any)
	if details["attribute_schema.0.key"] != "invalid_attribute_key" || details["attribute_schema.0.options"] != "options_required" {
		t.Fatalf("unexpected details: %v", details)
	}

	// The operator can read but not write
	status, list := e.request(t, "operator", "GET", "/categories", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, list)
	if n := len(list["categories"].([]any)); n != 1 {
		t.Fatalf("expected 1 category, got %v", list)
	}
	status, body = e.request(t, "operator", "POST", "/categories", map[string]any{"name": "Mine"})
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)

	// A category without a template is fine
	status, stationery := e.request(t, "admin", "POST", "/categories", map[string]any{"name": "Stationery"})
	testutil.ExpectStatus(t, status, http.StatusCreated, stationery)
	if s := stationery["attribute_schema"].([]any); len(s) != 0 {
		t.Fatalf("expected an empty template, got %v", s)
	}

	// Natural order in the list: "Bin 2" before "Bin 10"
	for _, name := range []string{"Bin 10", "Bin 2"} {
		status, body = e.request(t, "admin", "POST", "/categories", map[string]any{"name": name})
		testutil.ExpectStatus(t, status, http.StatusCreated, body)
	}
	_, list = e.request(t, "admin", "GET", "/categories", nil)
	var names []string
	for _, c := range list["categories"].([]any) {
		names = append(names, c.(map[string]any)["name"].(string))
	}
	if names[0] != "Bin 2" || names[1] != "Bin 10" {
		t.Fatalf("expected natural order, got %v", names)
	}

	// Get
	status, body = e.request(t, "operator", "GET", "/categories/"+id, nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)

	// Delete one without products
	status, body = e.request(t, "admin", "DELETE", "/categories/"+stationery["id"].(string), nil)
	testutil.ExpectStatus(t, status, http.StatusNoContent, body)
	status, body = e.request(t, "admin", "GET", "/categories/"+stationery["id"].(string), nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
}

func TestTemplateChangesMustFitTheProducts(t *testing.T) {
	e := newTestEnv(t)
	_, created := e.request(t, "admin", "POST", "/categories", fasteners)
	id := created["id"].(string)

	// Two products that use the category; the second one has no length.
	e.exec(t, `INSERT INTO products (org_id, category_id, sku, name, unit, attributes) VALUES
		($1, $2, 'S-1', 'Screw M6 x 20', 'unit', '{"diameter_mm": 6, "length_mm": 20, "head": "hex"}'),
		($1, $2, 'S-2', 'Screw M8', 'unit', '{"diameter_mm": 8}')`, e.orgID, id)

	// The list counts them
	_, body := e.request(t, "admin", "GET", "/categories/"+id, nil)
	if body["product_count"] != float64(2) {
		t.Fatalf("expected product_count 2, got %v", body)
	}

	// Making the length required breaks S-2: 409 with what fails
	breaking := map[string]any{
		"name": "Fasteners",
		"attribute_schema": []map[string]any{
			{"key": "diameter_mm", "label": "Diameter", "type": "number", "unit": "mm", "required": true},
			{"key": "length_mm", "label": "Length", "type": "number", "unit": "mm", "required": true},
			{"key": "head", "label": "Head", "type": "option", "options": []string{"hex", "allen"}},
		},
	}
	status, body := e.request(t, "admin", "PUT", "/categories/"+id, breaking)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	details := body["details"].(map[string]any)
	if body["code"] != "schema_breaks_products" || details["products"] != "1" || details["attributes.length_mm"] != "required" {
		t.Fatalf("unexpected conflict: %v", body)
	}

	// Removing the "hex" option breaks S-1
	noHex := map[string]any{
		"name": "Fasteners",
		"attribute_schema": []map[string]any{
			{"key": "diameter_mm", "label": "Diameter", "type": "number", "required": true},
			{"key": "length_mm", "label": "Length", "type": "number"},
			{"key": "head", "label": "Head", "type": "option", "options": []string{"allen"}},
		},
	}
	status, body = e.request(t, "admin", "PUT", "/categories/"+id, noHex)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	if body["details"].(map[string]any)["attributes.head"] != "invalid_option" {
		t.Fatalf("unexpected conflict: %v", body)
	}

	// A change that fits (new optional field, new option, new label): 200
	fits := map[string]any{
		"name": "Screws and bolts",
		"attribute_schema": []map[string]any{
			{"key": "diameter_mm", "label": "Thread diameter", "type": "number", "unit": "mm", "required": true},
			{"key": "length_mm", "label": "Length", "type": "number", "unit": "mm"},
			{"key": "head", "label": "Head", "type": "option", "options": []string{"hex", "allen", "phillips"}},
			{"key": "standard", "label": "Standard", "type": "text"},
		},
	}
	status, body = e.request(t, "admin", "PUT", "/categories/"+id, fits)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["name"] != "Screws and bolts" || len(body["attribute_schema"].([]any)) != 4 {
		t.Fatalf("unexpected update: %v", body)
	}

	// A category in use cannot be deleted
	status, body = e.request(t, "admin", "DELETE", "/categories/"+id, nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	if body["code"] != "category_in_use" {
		t.Fatalf("expected category_in_use, got %v", body)
	}
}

func TestCategoriesOfAnotherOrganizationAreInvisible(t *testing.T) {
	a := newTestEnv(t)
	b := newTestEnv(t)
	_, created := a.request(t, "admin", "POST", "/categories", fasteners)
	id := created["id"].(string)

	for _, method := range []string{"GET", "PUT", "DELETE"} {
		status, body := b.request(t, "admin", method, "/categories/"+id, fasteners)
		testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	}
}
