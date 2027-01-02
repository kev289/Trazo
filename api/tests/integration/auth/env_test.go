// Integration tests for auth and users against a real Postgres.
//
// The server is built just like in cmd/server/main.go, with dev mode OFF and
// the real auth middleware, so it also tests that the X-Org-ID header opens
// nothing in production.
package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/clientip"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/products"
	"github.com/kev289/trazo/api/internal/users"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

const password = "safe-password-123"

type testServer struct {
	srv  *httptest.Server
	pool *pgxpool.Pool
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	pool := testutil.Connect(t)

	mux := http.NewServeMux()
	protected := http.NewServeMux()
	svc := auth.NewService(auth.NewRepo(pool))
	// Cookie without Secure because httptest uses http and not https.
	// Behind a "proxy": each test client says its own address in
	// X-Forwarded-For, so the per-IP limits of one test do not reach another.
	auth.NewHandler(svc, auth.Options{IP: clientip.Resolver{TrustProxy: true}, SignupEnabled: true}).Register(mux, protected)
	users.NewHandler(users.NewService(users.NewRepo(pool))).Register(protected)
	products.NewHandler(products.NewService(products.NewRepo(sqlcdb.New(pool)))).Register(protected)
	mux.Handle("/", auth.NewMiddleware(svc, false).Require(protected))

	s := &testServer{srv: httptest.NewServer(mux), pool: pool}
	t.Cleanup(s.srv.Close)
	return s
}

// client is a "browser": it keeps the cookies between requests (cookiejar).
type client struct {
	t    *testing.T
	base string
	http *http.Client
	ip   string // a documentation address (RFC 5737), one per client
}

func (s *testServer) newClient(t *testing.T) *client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, base: s.srv.URL, http: &http.Client{Jar: jar}, ip: fmt.Sprintf("198.51.%d.%d", rand.IntN(256), rand.IntN(256))}
}

// request sends the request and returns the status and the JSON body.
func (c *client) request(method, path string, body any, headers ...string) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, c.base+path, &buf)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-For", c.ip)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out) // 204 has no body
	return res.StatusCode, out
}

func expect(t *testing.T, got, want int, body map[string]any) {
	t.Helper()
	testutil.ExpectStatus(t, got, want, body)
}

// company signs up a new company and returns the client already signed in, the
// organization id and its site id. It deletes the company when the test ends.
func (s *testServer) company(t *testing.T, name string) (*client, string, string) {
	t.Helper()
	c := s.newClient(t)
	status, body := c.request("POST", "/auth/signup", map[string]any{
		"company":  name,
		"site":     "Central warehouse",
		"name":     "Admin of " + name,
		"email":    testutil.NewEmail(),
		"password": password,
	})
	expect(t, status, http.StatusCreated, body)
	orgID := body["organization"].(map[string]any)["id"].(string)
	testutil.DeleteOrgsOnCleanup(t, s.pool, orgID)

	var siteID string
	if err := s.pool.QueryRow(context.Background(), `SELECT id FROM sites WHERE org_id = $1`, orgID).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	return c, orgID, siteID
}
