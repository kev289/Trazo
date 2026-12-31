package alerts_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func minStockPath(product, site uuid.UUID) string {
	return "/products/" + product.String() + "/sites/" + site.String() + "/min-stock"
}

// TestSiteMinimumOverridesProduct: a minimum set for one site wins over the
// product's; clearing it goes back to the product's. A site the product
// never reached can get a minimum too, and then it is watched with 0 in stock.
func TestSiteMinimumOverridesProduct(t *testing.T) {
	e := newTestEnv(t)
	e.move(t, "in", 10, e.siteA)

	status, body := e.request(t, "admin", "PUT", minStockPath(e.product, e.siteA), map[string]any{"min_stock": 12})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	e.check(t, e.siteA)
	if a := e.expectActive(t, e.siteA); a.min != 12 {
		t.Fatalf("expected the site minimum 12, got %v", a.min)
	}

	status, body = e.request(t, "admin", "PUT", minStockPath(e.product, e.siteA), map[string]any{"min_stock": nil})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	e.check(t, e.siteA)
	e.expectNoActive(t, e.siteA) // 10 is above the product's 5

	status, body = e.request(t, "admin", "PUT", minStockPath(e.product, e.siteB), map[string]any{"min_stock": 3})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if got := e.stock(t, e.siteB); got != 0 {
		t.Fatalf("setting a minimum must not change the stock, got %v", got)
	}
	e.check(t, e.siteB)
	e.expectActive(t, e.siteB)

	// The answer is the product's detail, with the minimum of each site.
	levels, _ := body["stock_levels"].([]any)
	found := false
	for _, l := range levels {
		level := l.(map[string]any)
		if level["site_id"] == e.siteB.String() {
			found = true
			if level["site_min_stock"] != 3.0 || level["min_stock"] != 3.0 {
				t.Fatalf("unexpected level %v", level)
			}
		}
		if level["site_id"] == e.siteA.String() && (level["site_min_stock"] != nil || level["min_stock"] != float64(productMin)) {
			t.Fatalf("site A should use the product minimum, got %v", level)
		}
	}
	if !found {
		t.Fatalf("site B missing from %v", body)
	}
}

func TestMinStockRouteRules(t *testing.T) {
	e := newTestEnv(t)
	path := minStockPath(e.product, e.siteA)

	status, body := e.request(t, "operator", "PUT", path, map[string]any{"min_stock": 2})
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)

	status, body = e.request(t, "admin", "PUT", path, map[string]any{"min_stock": -1})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	testutil.ExpectCode(t, body, "invalid_input")

	status, body = e.request(t, "admin", "PUT", minStockPath(uuid.New(), e.siteA), map[string]any{"min_stock": 2})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	testutil.ExpectCode(t, body, "not_found")

	status, body = e.request(t, "admin", "PUT", minStockPath(e.product, uuid.New()), map[string]any{"min_stock": 2})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	testutil.ExpectCode(t, body, "site_not_found")

	e.exec(t, `UPDATE sites SET active = false WHERE id = $1`, e.siteB)
	status, body = e.request(t, "admin", "PUT", minStockPath(e.product, e.siteB), map[string]any{"min_stock": 2})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "site_inactive")
}

// TestListAndAcknowledge: who sees which alerts, and what acknowledging does.
func TestListAndAcknowledge(t *testing.T) {
	e := newTestEnv(t)
	e.move(t, "in", 1, e.siteA)
	e.move(t, "in", 2, e.siteB)
	e.check(t, e.siteA)
	e.check(t, e.siteB)
	alertA, alertB := e.expectActive(t, e.siteA), e.expectActive(t, e.siteB)

	// The admin sees both; the operator only their site, whatever they ask for.
	status, body := e.request(t, "admin", "GET", "/alerts", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["active"] != 2.0 || body["unacknowledged"] != 2.0 || len(body["alerts"].([]any)) != 2 {
		t.Fatalf("unexpected admin list %v", body)
	}
	status, body = e.request(t, "admin", "GET", "/alerts?site_id="+e.siteB.String(), nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["active"] != 1.0 {
		t.Fatalf("the admin's site filter should leave 1, got %v", body)
	}
	status, body = e.request(t, "operator", "GET", "/alerts?site_id="+e.siteB.String(), nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	list := body["alerts"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["site_id"] != e.siteA.String() {
		t.Fatalf("the operator should only see site A, got %v", body)
	}
	first := list[0].(map[string]any)
	if first["sku"] != "TOR-M6-20" || first["site_name"] != "Site A" || first["min_stock"] != float64(productMin) || first["quantity"] != 1.0 {
		t.Fatalf("unexpected alert %v", first)
	}

	status, body = e.request(t, "admin", "GET", "/alerts?site_id=nope", nil)
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	testutil.ExpectCode(t, body, "invalid_input")

	// Another site's alert is "not found" to the operator.
	status, body = e.request(t, "operator", "POST", "/alerts/"+alertB.id.String()+"/acknowledge", nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	testutil.ExpectCode(t, body, "alert_not_found")

	status, body = e.request(t, "operator", "POST", "/alerts/"+alertA.id.String()+"/acknowledge", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	acknowledgedAt := body["acknowledged_at"]
	if acknowledgedAt == nil {
		t.Fatalf("expected acknowledged_at, got %v", body)
	}
	// Twice: still 200, and it keeps the first time.
	status, body = e.request(t, "admin", "POST", "/alerts/"+alertA.id.String()+"/acknowledge", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["acknowledged_at"] != acknowledgedAt {
		t.Fatalf("a second acknowledge must keep the first time, got %v", body)
	}

	// The acknowledged one stays active but goes last, with who saw it.
	status, body = e.request(t, "admin", "GET", "/alerts", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	list = body["alerts"].([]any)
	if body["active"] != 2.0 || body["unacknowledged"] != 1.0 {
		t.Fatalf("unexpected counts %v", body)
	}
	last := list[1].(map[string]any)
	if last["id"] != alertA.id.String() || last["acknowledged_by_name"] != "Oscar" {
		t.Fatalf("the acknowledged alert should be last, by Oscar: %v", list)
	}

	// Resolved: it cannot be acknowledged any more.
	e.move(t, "in", 10, e.siteB)
	e.check(t, e.siteB)
	status, body = e.request(t, "admin", "POST", "/alerts/"+alertB.id.String()+"/acknowledge", nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "alert_resolved")

	status, body = e.request(t, "admin", "POST", "/alerts/"+uuid.NewString()+"/acknowledge", nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	status, body = e.request(t, "", "POST", "/alerts/"+alertA.id.String()+"/acknowledge", nil)
	testutil.ExpectStatus(t, status, http.StatusUnauthorized, body)
}
