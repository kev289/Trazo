package sites_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestDeactivateSiteRules(t *testing.T) {
	e := newTestEnv(t)

	// The only site cannot be deactivated
	status, body := e.request(t, "admin", "POST", "/sites/"+e.main.String()+"/deactivate", nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "last_active_site")

	_, north := e.request(t, "admin", "POST", "/sites", map[string]any{"name": "North"})
	northID := north["id"].(string)

	// The main site has an active operator
	status, body = e.request(t, "admin", "POST", "/sites/"+e.main.String()+"/deactivate", nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "site_has_users")

	// North has stock: it has to be moved out first
	status, body = e.movement(t, northID, "in", 5)
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "site_has_stock")

	// Move it to the main site, then it can close
	status, body = e.request(t, "admin", "POST", "/transfers", map[string]any{
		"product_id": e.product, "from_site_id": northID, "to_site_id": e.main, "quantity": 5, "idempotency_key": uuid.NewString(),
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["active"] != false {
		t.Fatalf("expected an inactive site, got %v", body)
	}

	// Deactivating it again does nothing and is fine
	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)

	// GET /sites hides it; include_inactive shows it
	_, list := e.request(t, "admin", "GET", "/sites", nil)
	if names := siteNames(list); len(names) != 1 {
		t.Fatalf("expected only the active site, got %v", names)
	}
	_, list = e.request(t, "admin", "GET", "/sites?include_inactive=true", nil)
	if names := siteNames(list); len(names) != 2 {
		t.Fatalf("expected both sites, got %v", names)
	}

	// An inactive site takes no movements, no transfers and no users
	status, body = e.movement(t, northID, "in", 1)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "site_inactive")
	status, body = e.request(t, "admin", "POST", "/transfers", map[string]any{
		"product_id": e.product, "from_site_id": e.main, "to_site_id": northID, "quantity": 1, "idempotency_key": uuid.NewString(),
	})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "site_inactive")
	status, body = e.request(t, "admin", "POST", "/users", map[string]any{
		"name": "Nina", "role": "operator", "site_id": northID, "badge": "B-NINA",
	})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "site_inactive")

	// Its history is still there
	var count int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM movements WHERE site_id = $1`, northID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("expected the 2 movements of North to stay, got %d", count)
	}

	// Reactivate: movements work again
	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/activate", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	status, body = e.movement(t, northID, "in", 1)
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
}

// A retry of a movement recorded before the site was closed still gets its
// original answer (idempotency wins over "inactive").
func TestReplayAfterDeactivation(t *testing.T) {
	e := newTestEnv(t)
	_, north := e.request(t, "admin", "POST", "/sites", map[string]any{"name": "North"})
	northID := north["id"].(string)

	in := map[string]any{"product_id": e.product, "site_id": northID, "type": "in", "quantity": 2, "idempotency_key": uuid.NewString()}
	status, body := e.request(t, "admin", "POST", "/movements", in)
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	out := map[string]any{"product_id": e.product, "site_id": northID, "type": "out", "quantity": 2, "idempotency_key": uuid.NewString()}
	status, body = e.request(t, "admin", "POST", "/movements", out)
	testutil.ExpectStatus(t, status, http.StatusCreated, body)

	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)

	status, body = e.request(t, "admin", "POST", "/movements", out)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["replayed"] != true {
		t.Fatalf("expected a replay, got %v", body)
	}
}

// Stock outs and a deactivation at the same moment: either the deactivation
// sees stock and refuses, or every movement that got in left the site empty.
// Never an inactive site with stock.
func TestDeactivateWhileMovementsArrive(t *testing.T) {
	e := newTestEnv(t)
	_, north := e.request(t, "admin", "POST", "/sites", map[string]any{"name": "North"})
	northID := north["id"].(string)

	for round := 0; round < 10; round++ {
		// Reactivate and leave 0 stock at North
		e.request(t, "admin", "POST", "/sites/"+northID+"/activate", nil)

		var wg sync.WaitGroup
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				e.movement(t, northID, "in", 1)
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
		}()
		wg.Wait()

		var active bool
		var stock float64
		err := e.pool.QueryRow(context.Background(), `
			SELECT s.active, coalesce((SELECT sum(quantity) FROM stock_levels WHERE site_id = s.id), 0)
			FROM sites s WHERE s.id = $1`, northID).Scan(&active, &stock)
		if err != nil {
			t.Fatal(err)
		}
		if !active && stock > 0 {
			t.Fatalf("round %d: the site was deactivated with %v in stock", round, stock)
		}

		// Empty North again for the next round
		if stock > 0 {
			status, body := e.request(t, "admin", "POST", "/transfers", map[string]any{
				"product_id": e.product, "from_site_id": northID, "to_site_id": e.main, "quantity": stock, "idempotency_key": uuid.NewString(),
			})
			testutil.ExpectStatus(t, status, http.StatusCreated, body)
		}
	}
}
