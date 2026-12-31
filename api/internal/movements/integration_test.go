package movements

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
)

// Integration tests: they run the routes against a real Postgres with the
// migrations applied. This is where the transaction and the idempotency are
// really tested, including requests that arrive at the same time.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./internal/movements/
//
// Each test creates its own organization and deletes it at the end.

type testEnv struct {
	srv      *httptest.Server
	pool     *pgxpool.Pool
	orgID    uuid.UUID
	siteA    uuid.UUID // the operator's site
	siteB    uuid.UUID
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
	ctx := context.Background()
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}

	e := &testEnv{pool: pool, orgID: uuid.New(), siteA: uuid.New(), siteB: uuid.New(), product: uuid.New()}
	adminID, operatorID := uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $3, 'Site A'), ($2, $3, 'Site B')`, e.siteA, e.siteB, e.orgID)
	e.exec(t, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`,
		adminID, e.orgID, adminID.String()+"@test.trazo")
	e.exec(t, `INSERT INTO users (id, org_id, site_id, name, role) VALUES ($1, $2, $3, 'Oscar', 'operator')`,
		operatorID, e.orgID, e.siteA)
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit) VALUES ($1, $2, 'TOR-M6-20', 'Screw M6 x 20', 'unit')`,
		e.product, e.orgID)

	e.admin = auth.Session{UserID: adminID, OrgID: e.orgID, Role: auth.RoleAdmin}
	e.operator = auth.Session{UserID: operatorID, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.siteA}

	mux := http.NewServeMux()
	NewHandler(NewService(NewRepo(pool))).Register(mux)
	e.srv = httptest.NewServer(e.asUser(mux))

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

// asUser plays the role of the auth middleware: the X-Test-As header says
// which test user makes the request ("admin" or "operator").
func (e *testEnv) asUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Test-As") {
		case "admin":
			r = r.WithContext(auth.WithSession(r.Context(), e.admin))
		case "operator":
			r = r.WithContext(auth.WithSession(r.Context(), e.operator))
		}
		next.ServeHTTP(w, r)
	})
}

func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("running %q: %v", sql, err)
	}
}

// request sends a request as the given user. It is safe to call from several
// goroutines at once (it uses t.Errorf, not t.Fatal).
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
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Errorf("%s %s: the response is not JSON: %v", method, path, err)
	}
	return res.StatusCode, out
}

// stock reads the stock straight from the table.
func (e *testEnv) stock(t *testing.T, site uuid.UUID) float64 {
	t.Helper()
	var q float64
	err := e.pool.QueryRow(context.Background(),
		`SELECT coalesce((SELECT quantity FROM stock_levels WHERE product_id = $1 AND site_id = $2), 0)`,
		e.product, site).Scan(&q)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func (e *testEnv) countMovements(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM movements WHERE org_id = $1`, e.orgID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// stockSum is the sum of every movement of a site: it must always equal the stock.
func (e *testEnv) movementSum(t *testing.T, site uuid.UUID) float64 {
	t.Helper()
	var q float64
	err := e.pool.QueryRow(context.Background(),
		`SELECT coalesce(sum(quantity), 0) FROM movements WHERE product_id = $1 AND site_id = $2`, e.product, site).Scan(&q)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func (e *testEnv) movement(typ string, quantity float64, site uuid.UUID) map[string]any {
	return map[string]any{
		"product_id":      e.product,
		"site_id":         site,
		"type":            typ,
		"quantity":        quantity,
		"idempotency_key": uuid.NewString(),
	}
}

func TestInAndOutUpdateTheStock(t *testing.T) {
	e := newTestEnv(t)

	status, body := e.request(t, "operator", "POST", "/movements", e.movement("in", 10, e.siteA))
	if status != http.StatusCreated || body["stock"] != 10.0 {
		t.Fatalf("in: expected 201 with stock 10, got %d %v", status, body)
	}

	status, body = e.request(t, "operator", "POST", "/movements", e.movement("out", 3.5, e.siteA))
	if status != http.StatusCreated || body["stock"] != 6.5 {
		t.Fatalf("out: expected 201 with stock 6.5, got %d %v", status, body)
	}
	if q := body["movement"].(map[string]any)["quantity"]; q != -3.5 {
		t.Fatalf("an out is stored negative, got %v", q)
	}
	if got := e.stock(t, e.siteA); got != 6.5 {
		t.Fatalf("stock in the table: %v", got)
	}
}

func TestOutWithoutEnoughStockChangesNothing(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 2, e.siteA))

	status, body := e.request(t, "admin", "POST", "/movements", e.movement("out", 5, e.siteA))
	if status != http.StatusConflict || body["code"] != "insufficient_stock" {
		t.Fatalf("expected 409 insufficient_stock, got %d %v", status, body)
	}
	if available := body["details"].(map[string]any)["available"]; available != "2" {
		t.Fatalf("expected available 2, got %v", available)
	}
	// The transaction was rolled back: neither the movement nor the stock changed.
	if n := e.countMovements(t); n != 1 {
		t.Fatalf("expected only the in, got %d movements", n)
	}
	if got := e.stock(t, e.siteA); got != 2 {
		t.Fatalf("stock must stay 2, got %v", got)
	}

	// An out at a site where the product never arrived: also insufficient.
	status, _ = e.request(t, "admin", "POST", "/movements", e.movement("out", 1, e.siteB))
	if status != http.StatusConflict {
		t.Fatalf("expected 409 at a site without stock, got %d", status)
	}
}

func TestRetryWithTheSameKeyCountsOnce(t *testing.T) {
	e := newTestEnv(t)
	m := e.movement("in", 4, e.siteA)

	status, first := e.request(t, "operator", "POST", "/movements", m)
	if status != http.StatusCreated {
		t.Fatalf("expected 201, got %d %v", status, first)
	}
	status, second := e.request(t, "operator", "POST", "/movements", m)
	if status != http.StatusOK || second["replayed"] != true {
		t.Fatalf("a retry must answer 200 with replayed, got %d %v", status, second)
	}
	firstID := first["movement"].(map[string]any)["id"]
	if second["movement"].(map[string]any)["id"] != firstID {
		t.Fatal("the retry must return the original movement")
	}
	if got := e.stock(t, e.siteA); got != 4 {
		t.Fatalf("the stock must count the movement once, got %v", got)
	}
}

func TestSameKeyForADifferentMovementIsAConflict(t *testing.T) {
	e := newTestEnv(t)
	m := e.movement("in", 4, e.siteA)
	e.request(t, "admin", "POST", "/movements", m)

	m["quantity"] = 40.0
	status, body := e.request(t, "admin", "POST", "/movements", m)
	if status != http.StatusConflict || body["code"] != "idempotency_key_reused" {
		t.Fatalf("expected 409 idempotency_key_reused, got %d %v", status, body)
	}
	if got := e.stock(t, e.siteA); got != 4 {
		t.Fatalf("stock must stay 4, got %v", got)
	}
}

// TestConcurrentRetries sends the same movement 20 times at once, as a client
// on a bad network that retries quickly. Exactly one must be recorded.
func TestConcurrentRetries(t *testing.T) {
	e := newTestEnv(t)
	m := e.movement("in", 5, e.siteA)

	var wg sync.WaitGroup
	statuses := make([]int, 20)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i], _ = e.request(t, "operator", "POST", "/movements", m)
		}()
	}
	wg.Wait()

	created := 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			created++
		case http.StatusOK:
		default:
			t.Fatalf("unexpected status %d", s)
		}
	}
	if created != 1 {
		t.Fatalf("exactly one request must create the movement, %d did", created)
	}
	if n := e.countMovements(t); n != 1 {
		t.Fatalf("expected 1 movement, got %d", n)
	}
	if got := e.stock(t, e.siteA); got != 5 {
		t.Fatalf("expected stock 5, got %v", got)
	}
}

// TestConcurrentOutsNeverGoNegative: 10 in stock and 15 people take 1 at the
// same moment. Exactly 10 succeed and the stock ends at 0, never -5.
func TestConcurrentOutsNeverGoNegative(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 10, e.siteA))

	var wg sync.WaitGroup
	statuses := make([]int, 15)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i], _ = e.request(t, "operator", "POST", "/movements", e.movement("out", 1, e.siteA))
		}()
	}
	wg.Wait()

	ok, refused := 0, 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			ok++
		case http.StatusConflict:
			refused++
		default:
			t.Fatalf("unexpected status %d", s)
		}
	}
	if ok != 10 || refused != 5 {
		t.Fatalf("expected 10 accepted and 5 refused, got %d and %d", ok, refused)
	}
	if got := e.stock(t, e.siteA); got != 0 {
		t.Fatalf("expected stock 0, got %v", got)
	}
	if sum := e.movementSum(t, e.siteA); sum != 0 {
		t.Fatalf("the movements must add up to the stock, got %v", sum)
	}
}

func TestTransfer(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 10, e.siteA))

	transfer := map[string]any{
		"product_id":      e.product,
		"to_site_id":      e.siteB,
		"quantity":        4,
		"note":            "for the night shift",
		"idempotency_key": uuid.NewString(),
	}
	// The operator sends from their own site (from_site_id is left out).
	status, body := e.request(t, "operator", "POST", "/transfers", transfer)
	if status != http.StatusCreated || body["from_stock"] != 6.0 || body["to_stock"] != 4.0 {
		t.Fatalf("expected 201 with 6 and 4, got %d %v", status, body)
	}
	out := body["out"].(map[string]any)
	in := body["in"].(map[string]any)
	if out["transfer_id"] != in["transfer_id"] || out["transfer_id"] != body["transfer_id"] {
		t.Fatal("both rows must share the transfer id")
	}
	if out["quantity"] != -4.0 || in["quantity"] != 4.0 || out["type"] != "transfer" {
		t.Fatalf("unexpected rows: %v / %v", out, in)
	}

	// Retry: nothing moves twice.
	status, body = e.request(t, "operator", "POST", "/transfers", transfer)
	if status != http.StatusOK || body["replayed"] != true {
		t.Fatalf("expected a replay, got %d %v", status, body)
	}
	if e.stock(t, e.siteA) != 6 || e.stock(t, e.siteB) != 4 {
		t.Fatal("a replayed transfer must not move stock again")
	}
}

func TestTransferWithoutEnoughStockMovesNothing(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 3, e.siteA))

	status, body := e.request(t, "admin", "POST", "/transfers", map[string]any{
		"product_id":      e.product,
		"from_site_id":    e.siteA,
		"to_site_id":      e.siteB,
		"quantity":        5,
		"idempotency_key": uuid.NewString(),
	})
	if status != http.StatusConflict || body["code"] != "insufficient_stock" {
		t.Fatalf("expected 409, got %d %v", status, body)
	}
	// Neither half was saved: no "in" at B without its "out" at A.
	if n := e.countMovements(t); n != 1 {
		t.Fatalf("expected only the first in, got %d movements", n)
	}
	if e.stock(t, e.siteA) != 3 || e.stock(t, e.siteB) != 0 {
		t.Fatal("the stock of both sites must stay as it was")
	}
}

// TestOppositeTransfersAtTheSameTime: transfers A→B and B→A of the same
// product at the same moment. Without locking the rows in a fixed order they
// could deadlock. Every one must succeed and the total must stay the same.
func TestOppositeTransfersAtTheSameTime(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 100, e.siteA))
	e.request(t, "admin", "POST", "/movements", e.movement("in", 100, e.siteB))

	var wg sync.WaitGroup
	statuses := make([]int, 30)
	for i := range statuses {
		from, to := e.siteA, e.siteB
		if i%2 == 1 {
			from, to = to, from
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i], _ = e.request(t, "admin", "POST", "/transfers", map[string]any{
				"product_id":      e.product,
				"from_site_id":    from,
				"to_site_id":      to,
				"quantity":        1,
				"idempotency_key": uuid.NewString(),
			})
		}()
	}
	wg.Wait()

	for i, s := range statuses {
		if s != http.StatusCreated {
			t.Fatalf("transfer %d: expected 201, got %d", i, s)
		}
	}
	if total := e.stock(t, e.siteA) + e.stock(t, e.siteB); total != 200 {
		t.Fatalf("transfers must not create or lose stock, total %v", total)
	}
}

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

func TestHistoryFilters(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 10, e.siteA))
	e.request(t, "admin", "POST", "/movements", e.movement("in", 7, e.siteB))
	e.request(t, "admin", "POST", "/transfers", map[string]any{
		"product_id": e.product, "from_site_id": e.siteA, "to_site_id": e.siteB,
		"quantity": 2, "idempotency_key": uuid.NewString(),
	})

	list := func(as string, query url.Values) []any {
		t.Helper()
		status, body := e.request(t, as, "GET", "/movements?"+query.Encode(), nil)
		if status != http.StatusOK {
			t.Fatalf("GET /movements?%s: %d %v", query.Encode(), status, body)
		}
		return body["movements"].([]any)
	}

	if all := list("admin", url.Values{"product_id": {e.product.String()}}); len(all) != 4 {
		t.Fatalf("expected 4 rows for the product, got %d", len(all))
	}

	// The operator only sees site A: the in of 10 and the transfer out.
	rows := list("operator", nil)
	if len(rows) != 2 {
		t.Fatalf("the operator must see 2 rows, got %d", len(rows))
	}
	newest := rows[0].(map[string]any)
	if newest["type"] != "transfer" || newest["counterpart_site_name"] != "Site B" || newest["product_sku"] != "TOR-M6-20" {
		t.Fatalf("the newest row should be the transfer to Site B: %v", newest)
	}

	// A date range that ends before everything was recorded brings nothing.
	past := time.Now().Add(-time.Hour).Format(time.RFC3339)
	if rows := list("admin", url.Values{"to": {past}}); len(rows) != 0 {
		t.Fatalf("expected no rows before %s, got %d", past, len(rows))
	}

	// Pagination with has_more.
	status, body := e.request(t, "admin", "GET", "/movements?limit=3", nil)
	if status != http.StatusOK || body["has_more"] != true || len(body["movements"].([]any)) != 3 {
		t.Fatalf("expected 3 rows and has_more, got %v", body)
	}

	status, body = e.request(t, "admin", "GET", fmt.Sprintf("/movements?site_id=%s&from=yesterday", e.siteA), nil)
	if status != http.StatusBadRequest || body["details"].(map[string]any)["from"] != "invalid_date" {
		t.Fatalf("expected invalid_date, got %d %v", status, body)
	}
}
