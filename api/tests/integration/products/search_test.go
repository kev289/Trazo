package products_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

// The bug: searching "M6" listed "Screw M10" before "Screw M6". The order must
// follow relevance first and then the natural order of the numbers.
func TestSearchOrdersByRelevanceAndNaturally(t *testing.T) {
	e := newTestEnv(t)

	// Inserted in a mixed order on purpose.
	for _, p := range []struct{ sku, name string }{
		{"SCR-M10", "Screw M10"},
		{"SCR-M60", "Screw M60"},
		{"SCR-M6X20", "Screw M6x20"},
		{"SCR-M8", "screw m8"},
		{"SCR-M6", "Screw M6"},
	} {
		status, body := e.request(t, "POST", "/products", map[string]any{"sku": p.sku, "name": p.name, "unit": "unit"})
		testutil.ExpectStatus(t, status, http.StatusCreated, body)
	}

	skus := func(q string) []string {
		t.Helper()
		path := "/products?limit=20"
		if q != "" {
			path += "&q=" + url.QueryEscape(q)
		}
		status, list := e.request(t, "GET", path, nil)
		testutil.ExpectStatus(t, status, http.StatusOK, list)
		var out []string
		for _, p := range list["products"].([]any) {
			out = append(out, p.(map[string]any)["sku"].(string))
		}
		return out
	}

	cases := []struct {
		q     string
		first []string // the first results, in this order
	}{
		// The list without a search: natural order, case does not matter.
		{"", []string{"SCR-M6", "SCR-M6X20", "SCR-M8", "SCR-M10", "SCR-M60"}},
		// "M6" as a token comes first (M6 and M6x20); M60 and M10 only after.
		{"m6", []string{"SCR-M6", "SCR-M6X20"}},
		// A word that every product has: natural order of the rest.
		{"screw", []string{"SCR-M6", "SCR-M6X20", "SCR-M8", "SCR-M10", "SCR-M60"}},
		// An exact SKU beats everything.
		{"scr-m10", []string{"SCR-M10"}},
	}
	for _, c := range cases {
		got := skus(c.q)
		if len(got) < len(c.first) {
			t.Errorf("search %q: expected at least %v, got %v", c.q, c.first, got)
			continue
		}
		for i, want := range c.first {
			if got[i] != want {
				t.Errorf("search %q: expected %v first, got %v", c.q, c.first, got)
				break
			}
		}
	}

	// "M6" must not put M10 above M60: both only share part of the token.
	got := skus("m6")
	pos := map[string]int{}
	for i, s := range got {
		pos[s] = i
	}
	if i, ok := pos["SCR-M10"]; ok && i < pos["SCR-M6"] {
		t.Errorf("search m6: M10 came before M6: %v", got)
	}
}

// Characters with a meaning in regular expressions must be taken literally.
func TestSearchWithRegexCharacters(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.request(t, "POST", "/products", map[string]any{"sku": "TAPE-1.5", "name": "Tape (1.5 cm)", "unit": "roll"})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)

	for _, q := range []string{"(1.5", "1.5 cm)", "tape (", "[", "\\"} {
		status, list := e.request(t, "GET", "/products?q="+url.QueryEscape(q), nil)
		testutil.ExpectStatus(t, status, http.StatusOK, list)
	}
}

func TestAttributesNeedACategory(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.request(t, "POST", "/products", map[string]any{
		"sku": "LOOSE-1", "name": "Loose part", "unit": "unit", "attributes": map[string]any{"color": "red"},
	})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	if body["details"].(map[string]any)["attributes"] != "attributes_without_category" {
		t.Fatalf("expected attributes_without_category, got %v", body)
	}
}
