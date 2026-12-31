// The test package is sites_test (and not sites) so it can import movements
// and users, which themselves import sites. Go allows that only from an
// external test package.
package sites_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/sites"
	"github.com/kev289/trazo/api/internal/users"
)

// Integration tests against a real Postgres (migrations applied). They wire
// sites, movements and users together, because deactivating a site is a
// promise the other two modules have to keep.

type testEnv struct {
	srv      *httptest.Server
	pool     *pgxpool.Pool
	orgID    uuid.UUID
	main     uuid.UUID // site of the operator
	product  uuid.UUID
	admin    auth.Session
	operator auth.Session
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbURL := os.Getenv("TRAZO_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TRAZO_TEST_DATABASE_URL is not set; skipping the integration test")
	}
	pool, err := db.Connect(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	e := &testEnv{pool: pool, orgID: uuid.New(), main: uuid.New(), product: uuid.New()}
	adminID, operatorID := uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Main warehouse')`, e.main, e.orgID)
	e.exec(t, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`,
		adminID, e.orgID, adminID.String()+"@test.trazo")
	e.exec(t, `INSERT INTO users (id, org_id, site_id, name, role, badge) VALUES ($1, $2, $3, 'Oscar', 'operator', $4)`,
		operatorID, e.orgID, e.main, operatorID.String())
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit) VALUES ($1, $2, 'P-1', 'Paper ream', 'unit')`, e.product, e.orgID)
	e.admin = auth.Session{UserID: adminID, OrgID: e.orgID, Role: auth.RoleAdmin}
	e.operator = auth.Session{UserID: operatorID, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.main}

	mux := http.NewServeMux()
	sites.NewHandler(sites.NewService(sites.NewRepo(pool))).Register(mux)
	movements.NewHandler(movements.NewService(movements.NewRepo(pool))).Register(mux)
	users.NewHandler(users.NewService(users.NewRepo(pool))).Register(mux)
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Test-As") {
		case "admin":
			r = r.WithContext(auth.WithSession(r.Context(), e.admin))
		case "operator":
			r = r.WithContext(auth.WithSession(r.Context(), e.operator))
		}
		mux.ServeHTTP(w, r)
	}))

	t.Cleanup(func() {
		e.srv.Close()
		e.exec(t, `DELETE FROM movements WHERE org_id = $1`, e.orgID)
		e.exec(t, `DELETE FROM stock_levels WHERE org_id = $1`, e.orgID)
		e.exec(t, `DELETE FROM products WHERE org_id = $1`, e.orgID)
		e.exec(t, `DELETE FROM users WHERE org_id = $1`, e.orgID)
		e.exec(t, `DELETE FROM sites WHERE org_id = $1`, e.orgID)
		e.exec(t, `DELETE FROM organizations WHERE id = $1`, e.orgID)
		pool.Close()
	})
	return e
}

func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("running %q: %v", sql, err)
	}
}

// request is safe from several goroutines (t.Errorf, not t.Fatal).
func (e *testEnv) request(t *testing.T, as, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Error(err)
			return 0, nil
		}
	}
	req, err := http.NewRequest(method, e.srv.URL+path, &buf)
	if err != nil {
		t.Error(err)
		return 0, nil
	}
	req.Header.Set("X-Test-As", as)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return 0, nil
	}
	defer res.Body.Close()
	out := map[string]any{}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Errorf("%s %s: the response is not JSON: %v", method, path, err)
	}
	return res.StatusCode, out
}

func expectStatus(t *testing.T, got, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("status %d, expected %d; body: %v", got, want, body)
	}
}

func expectCode(t *testing.T, body map[string]any, code string) {
	t.Helper()
	if body["code"] != code {
		t.Fatalf("expected code %q, got %v", code, body)
	}
}

func (e *testEnv) movement(t *testing.T, site string, typ string, qty float64) (int, map[string]any) {
	t.Helper()
	return e.request(t, "admin", "POST", "/movements", map[string]any{
		"product_id": e.product, "site_id": site, "type": typ, "quantity": qty, "idempotency_key": uuid.NewString(),
	})
}

func siteNames(list map[string]any) []string {
	var names []string
	for _, s := range list["sites"].([]any) {
		names = append(names, s.(map[string]any)["name"].(string))
	}
	return names
}

func TestSitesCreateAndRename(t *testing.T) {
	e := newTestEnv(t)

	status, created := e.request(t, "admin", "POST", "/sites", map[string]any{"name": " Site 10 "})
	expectStatus(t, status, http.StatusCreated, created)
	if created["name"] != "Site 10" || created["active"] != true {
		t.Fatalf("unexpected site: %v", created)
	}
	status, body := e.request(t, "admin", "POST", "/sites", map[string]any{"name": "Site 2"})
	expectStatus(t, status, http.StatusCreated, body)

	// Natural order: "Main warehouse", "Site 2", "Site 10"
	_, list := e.request(t, "operator", "GET", "/sites", nil)
	if names := siteNames(list); len(names) != 3 || names[1] != "Site 2" || names[2] != "Site 10" {
		t.Fatalf("expected natural order, got %v", names)
	}

	// Duplicate name and empty name
	status, body = e.request(t, "admin", "POST", "/sites", map[string]any{"name": "Site 2"})
	expectStatus(t, status, http.StatusConflict, body)
	expectCode(t, body, "duplicate_site")
	status, body = e.request(t, "admin", "POST", "/sites", map[string]any{"name": "  "})
	expectStatus(t, status, http.StatusBadRequest, body)

	// Rename
	id := created["id"].(string)
	status, body = e.request(t, "admin", "PUT", "/sites/"+id, map[string]any{"name": "North plant"})
	expectStatus(t, status, http.StatusOK, body)
	if body["name"] != "North plant" {
		t.Fatalf("unexpected rename: %v", body)
	}

	// An operator cannot manage sites
	status, body = e.request(t, "operator", "POST", "/sites", map[string]any{"name": "Mine"})
	expectStatus(t, status, http.StatusForbidden, body)
	status, body = e.request(t, "operator", "POST", "/sites/"+id+"/deactivate", nil)
	expectStatus(t, status, http.StatusForbidden, body)
}

func TestDeactivateSiteRules(t *testing.T) {
	e := newTestEnv(t)

	// The only site cannot be deactivated
	status, body := e.request(t, "admin", "POST", "/sites/"+e.main.String()+"/deactivate", nil)
	expectStatus(t, status, http.StatusConflict, body)
	expectCode(t, body, "last_active_site")

	_, north := e.request(t, "admin", "POST", "/sites", map[string]any{"name": "North"})
	northID := north["id"].(string)

	// The main site has an active operator
	status, body = e.request(t, "admin", "POST", "/sites/"+e.main.String()+"/deactivate", nil)
	expectStatus(t, status, http.StatusConflict, body)
	expectCode(t, body, "site_has_users")

	// North has stock: it has to be moved out first
	status, body = e.movement(t, northID, "in", 5)
	expectStatus(t, status, http.StatusCreated, body)
	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
	expectStatus(t, status, http.StatusConflict, body)
	expectCode(t, body, "site_has_stock")

	// Move it to the main site, then it can close
	status, body = e.request(t, "admin", "POST", "/transfers", map[string]any{
		"product_id": e.product, "from_site_id": northID, "to_site_id": e.main, "quantity": 5, "idempotency_key": uuid.NewString(),
	})
	expectStatus(t, status, http.StatusCreated, body)
	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
	expectStatus(t, status, http.StatusOK, body)
	if body["active"] != false {
		t.Fatalf("expected an inactive site, got %v", body)
	}

	// Deactivating it again does nothing and is fine
	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
	expectStatus(t, status, http.StatusOK, body)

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
	expectStatus(t, status, http.StatusConflict, body)
	expectCode(t, body, "site_inactive")
	status, body = e.request(t, "admin", "POST", "/transfers", map[string]any{
		"product_id": e.product, "from_site_id": e.main, "to_site_id": northID, "quantity": 1, "idempotency_key": uuid.NewString(),
	})
	expectStatus(t, status, http.StatusConflict, body)
	expectCode(t, body, "site_inactive")
	status, body = e.request(t, "admin", "POST", "/users", map[string]any{
		"name": "Nina", "role": "operator", "site_id": northID, "badge": "B-NINA",
	})
	expectStatus(t, status, http.StatusConflict, body)
	expectCode(t, body, "site_inactive")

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
	expectStatus(t, status, http.StatusOK, body)
	status, body = e.movement(t, northID, "in", 1)
	expectStatus(t, status, http.StatusCreated, body)
}

// A retry of a movement recorded before the site was closed still gets its
// original answer (idempotency wins over "inactive").
func TestReplayAfterDeactivation(t *testing.T) {
	e := newTestEnv(t)
	_, north := e.request(t, "admin", "POST", "/sites", map[string]any{"name": "North"})
	northID := north["id"].(string)

	in := map[string]any{"product_id": e.product, "site_id": northID, "type": "in", "quantity": 2, "idempotency_key": uuid.NewString()}
	status, body := e.request(t, "admin", "POST", "/movements", in)
	expectStatus(t, status, http.StatusCreated, body)
	out := map[string]any{"product_id": e.product, "site_id": northID, "type": "out", "quantity": 2, "idempotency_key": uuid.NewString()}
	status, body = e.request(t, "admin", "POST", "/movements", out)
	expectStatus(t, status, http.StatusCreated, body)

	status, body = e.request(t, "admin", "POST", "/sites/"+northID+"/deactivate", nil)
	expectStatus(t, status, http.StatusOK, body)

	status, body = e.request(t, "admin", "POST", "/movements", out)
	expectStatus(t, status, http.StatusOK, body)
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
			expectStatus(t, status, http.StatusCreated, body)
		}
	}
}

func TestSitesOfAnotherOrganizationAreInvisible(t *testing.T) {
	a := newTestEnv(t)
	b := newTestEnv(t)
	for _, path := range []string{"/sites/" + a.main.String() + "/deactivate", "/sites/" + a.main.String() + "/activate"} {
		status, body := b.request(t, "admin", "POST", path, nil)
		expectStatus(t, status, http.StatusNotFound, body)
	}
	status, body := b.request(t, "admin", "PUT", "/sites/"+a.main.String(), map[string]any{"name": "Stolen"})
	expectStatus(t, status, http.StatusNotFound, body)
}
