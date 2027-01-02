// Integration tests of the invitations against a real Postgres, with the real
// auth middleware: inviting, opening the link, accepting it and signing in.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/invitations/
package invitations_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/invitations"
	"github.com/kev289/trazo/api/internal/platform/clientip"
	"github.com/kev289/trazo/api/internal/platform/ratelimit"
	"github.com/kev289/trazo/api/internal/users"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

const password = "safe-password-123"

type testEnv struct {
	srv    *httptest.Server
	pool   *pgxpool.Pool
	orgID  uuid.UUID
	site   uuid.UUID
	admin  *client
	signup bool
}

func newTestEnv(t *testing.T, signup bool) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	ip := clientip.Resolver{TrustProxy: true}
	mux, protected := http.NewServeMux(), http.NewServeMux()
	authSvc := auth.NewService(auth.NewRepo(pool))
	auth.NewHandler(authSvc, auth.Options{IP: ip, SignupEnabled: signup}).Register(mux, protected)
	users.NewHandler(users.NewService(users.NewRepo(pool))).Register(protected)
	invitations.NewHandler(invitations.NewService(invitations.NewRepo(pool), authSvc, "https://app.example.com"), ratelimit.New(pool), ip, false).Register(mux, protected)
	mux.Handle("/", auth.NewMiddleware(authSvc, false).Require(protected))
	e := &testEnv{srv: httptest.NewServer(mux), pool: pool, orgID: uuid.New(), site: uuid.New(), signup: signup}
	t.Cleanup(e.srv.Close)
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID)

	// The company and its admin, made directly: sign-up may be closed.
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	adminEmail := testutil.NewEmail()
	testutil.Exec(t, pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Clínica Demo')`, e.orgID)
	testutil.Exec(t, pool, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Consultorio 1')`, e.site, e.orgID)
	testutil.Exec(t, pool, `INSERT INTO users (org_id, name, role, email, password_hash) VALUES ($1, 'Ana', 'admin', $2, $3)`, e.orgID, adminEmail, hash)
	e.admin = e.newClient(t)
	status, body := e.admin.request("POST", "/auth/login", map[string]any{"email": adminEmail, "password": password})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	return e
}

type client struct {
	t    *testing.T
	base string
	http *http.Client
	ip   string
}

func (e *testEnv) newClient(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: e.srv.URL, http: &http.Client{Jar: jar}, ip: fmt.Sprintf("203.0.%d.%d", rand.IntN(256), rand.IntN(256))}
}

func (c *client) request(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, c.base+path, &buf)
	req.Header.Set("X-Forwarded-For", c.ip)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

// invite makes an invitation and returns it with the token of its link.
func (e *testEnv) invite(t *testing.T, body map[string]any) (map[string]any, string) {
	t.Helper()
	status, res := e.admin.request("POST", "/invitations", body)
	testutil.ExpectStatus(t, status, http.StatusCreated, res)
	link := res["link"].(string)
	const prefix = "https://app.example.com/invite/"
	if !strings.HasPrefix(link, prefix) {
		t.Fatalf("unexpected link %q", link)
	}
	return res["invitation"].(map[string]any), strings.TrimPrefix(link, prefix)
}

func (e *testEnv) userCount(t *testing.T, email string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE email = $1`, email).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
