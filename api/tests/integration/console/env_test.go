// Integration tests of the platform console against a real Postgres, with
// the real middlewares: its own sign-in, creating and suspending companies,
// plans, and the support access a company's admin allows.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/console/
package console_test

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

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/console"
	"github.com/kev289/trazo/api/internal/invitations"
	"github.com/kev289/trazo/api/internal/platform/clientip"
	"github.com/kev289/trazo/api/internal/platform/ratelimit"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

const password = "safe-password-123"

type testEnv struct {
	srv        *httptest.Server
	pool       *pgxpool.Pool
	adminEmail string
	console    *client // signed in to the console
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	ip := clientip.Resolver{TrustProxy: true}
	mux, protected := http.NewServeMux(), http.NewServeMux()
	authSvc := auth.NewService(auth.NewRepo(pool))
	auth.NewHandler(authSvc, auth.Options{IP: ip}).Register(mux, protected)
	invitations.NewHandler(invitations.NewService(invitations.NewRepo(pool), authSvc, "https://app.example.com"), ratelimit.New(pool), ip, false).Register(mux, protected)
	consoleSvc := console.NewService(console.NewRepo(pool), "https://app.example.com")
	console.NewHandler(consoleSvc, ip, false).Register(mux)
	mux.Handle("/", auth.NewMiddleware(authSvc, false).Require(protected))
	e := &testEnv{srv: httptest.NewServer(mux), pool: pool, adminEmail: testutil.NewEmail()}
	t.Cleanup(e.srv.Close)

	if err := consoleSvc.CreatePlatformAdmin(context.Background(), "Kevin", e.adminEmail, password); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for _, q := range []string{
			`DELETE FROM console_sessions WHERE admin_id IN (SELECT id FROM platform_admins WHERE email = $1)`,
			`DELETE FROM console_events WHERE admin_id IN (SELECT id FROM platform_admins WHERE email = $1) OR email = $1`,
			`DELETE FROM platform_admins WHERE email = $1`,
		} {
			if _, err := pool.Exec(ctx, q, e.adminEmail); err != nil {
				t.Errorf("cleaning up: %v", err)
			}
		}
	})
	e.console = e.newClient(t)
	status, body := e.console.request("POST", "/console/auth/login", map[string]any{"email": e.adminEmail, "password": password})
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
	return &client{t: t, base: e.srv.URL, http: &http.Client{Jar: jar}, ip: fmt.Sprintf("192.0.%d.%d", rand.IntN(256), rand.IntN(256))}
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

// company creates a company from the console and signs its first admin in by
// accepting the invitation. It returns the company's id and that admin.
func (e *testEnv) company(t *testing.T, name string) (string, *client, string) {
	t.Helper()
	email := testutil.NewEmail()
	status, body := e.console.request("POST", "/console/orgs", map[string]any{"company": name, "site": "Sede norte", "admin_email": email})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	orgID := body["organization"].(map[string]any)["id"].(string)
	testutil.DeleteOrgsOnCleanup(t, e.pool, orgID)
	token := strings.TrimPrefix(body["link"].(string), "https://app.example.com/invite/")
	admin := e.newClient(t)
	status, body = admin.request("POST", "/auth/invitations/"+token+"/accept", map[string]any{"name": "Dueña", "password": password})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	return orgID, admin, email
}
