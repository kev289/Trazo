// Integration tests of the purchase lists against a real Postgres: a list
// built from the stock alerts, editing it, receiving it (the entries as
// movements, once), the exports and who may use it.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/purchases/
package purchases_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/alerts"
	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/products"
	"github.com/kev289/trazo/api/internal/purchases"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type testEnv struct {
	srv    *httptest.Server
	pool   *pgxpool.Pool
	worker *alerts.Worker
	orgID  uuid.UUID
	site   uuid.UUID
	other  uuid.UUID // a second site
	// screws: min 5, target 20, supplier "Ferretería Norte"
	// cable:  min 4, no target (so 2 × 4 = 8), no supplier
	// gloves: min 2, always above it (never on the list)
	screws, cable, gloves uuid.UUID
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	e := &testEnv{
		pool: pool, orgID: uuid.New(), site: uuid.New(), other: uuid.New(),
		screws: uuid.New(), cable: uuid.New(), gloves: uuid.New(),
	}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID)
	adminID, operatorID := uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $3, 'Bodega Norte'), ($2, $3, 'Bodega Sur')`, e.site, e.other, e.orgID)
	e.exec(t, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`,
		adminID, e.orgID, testutil.NewEmail())
	e.exec(t, `INSERT INTO users (id, org_id, site_id, name, role) VALUES ($1, $2, $3, 'Oscar', 'operator')`,
		operatorID, e.orgID, e.site)
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit, min_stock, target_stock, supplier) VALUES
		($1, $4, 'TOR-M6-20', 'Tornillo M6 x 20', 'unidad', 5, 20, 'Ferretería Norte'),
		($2, $4, 'CAB-12', 'Cable 12 AWG', 'metro', 4, NULL, NULL),
		($3, $4, 'GUA-L', 'Guantes talla L', 'par', 2, NULL, 'Dotaciones SAS')`,
		e.screws, e.cable, e.gloves, e.orgID)

	e.worker = alerts.NewWorker(alerts.NewRepo(pool), alerts.NotifierFunc(func(context.Context, alerts.Event) {}), alerts.Config{SweepEvery: -1})

	mux := http.NewServeMux()
	movements.NewHandler(movements.NewService(movements.NewRepo(pool))).Register(mux)
	products.NewHandler(products.NewService(products.NewRepo(sqlcdb.New(pool)))).Register(mux)
	purchases.NewHandler(purchases.NewService(purchases.NewRepo(pool))).Register(mux)
	e.srv = testutil.ServeAs(t, mux, map[string]auth.Session{
		"admin":    {UserID: adminID, OrgID: e.orgID, Role: auth.RoleAdmin},
		"operator": {UserID: operatorID, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.site},
	})

	// Screws at 2 and cable at 1 are low; gloves at 10 are fine.
	e.move(t, e.screws, 2)
	e.move(t, e.cable, 1)
	e.move(t, e.gloves, 10)
	if _, err := e.worker.Sweep(context.Background(), &e.orgID); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	testutil.Exec(t, e.pool, sql, args...)
}

func (e *testEnv) request(t *testing.T, as, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return testutil.RequestAs(t, e.srv.URL, as, method, path, body)
}

// move records an entry at the test site.
func (e *testEnv) move(t *testing.T, product uuid.UUID, quantity float64) {
	t.Helper()
	status, body := e.request(t, "admin", "POST", "/movements", map[string]any{
		"product_id": product, "site_id": e.site, "type": "in", "quantity": quantity,
		"idempotency_key": uuid.NewString(),
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
}

// create makes the open list of the test site and returns it.
func (e *testEnv) create(t *testing.T) map[string]any {
	t.Helper()
	status, body := e.request(t, "admin", "POST", "/purchase-lists", map[string]any{"site_id": e.site})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	return body
}

func (e *testEnv) stock(t *testing.T, product uuid.UUID) float64 {
	t.Helper()
	var q float64
	err := e.pool.QueryRow(context.Background(),
		`SELECT coalesce((SELECT quantity FROM stock_levels WHERE product_id = $1 AND site_id = $2), 0)`,
		product, e.site).Scan(&q)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

// download gets an export and returns its status, content type and body.
func (e *testEnv) download(t *testing.T, path string) (int, string, []byte) {
	t.Helper()
	req, err := http.NewRequest("GET", e.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(testutil.HeaderTestAs, "admin")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header.Get("Content-Type"), body
}

func items(list map[string]any) []map[string]any {
	raw, _ := list["items"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, it := range raw {
		out = append(out, it.(map[string]any))
	}
	return out
}

func itemOf(t *testing.T, list map[string]any, product uuid.UUID) map[string]any {
	t.Helper()
	for _, it := range items(list) {
		if it["product_id"] == product.String() {
			return it
		}
	}
	t.Fatalf("product %s is not on the list: %v", product, list["items"])
	return nil
}
