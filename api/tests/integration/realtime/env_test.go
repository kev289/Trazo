// Integration tests of live stock: a real HTTP server, a real WebSocket and a
// real Postgres. A movement recorded through the API must reach the open
// sockets of its organization, and never another organization's.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/realtime/
package realtime_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/realtime"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

// org is one test organization with two sites and a product.
type org struct {
	id, siteA, siteB, product uuid.UUID
}

type testEnv struct {
	srv  *httptest.Server
	hub  *realtime.Hub
	orgA org
	orgB org
}

// The sessions ServeAs knows: an admin and an operator in A, an admin in B,
// and a dev-mode request that only has an organization.
func newTestEnv(t *testing.T, opts realtime.Options) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	e := &testEnv{orgA: newOrg(), orgB: newOrg()}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgA.id, e.orgB.id)

	sessions := map[string]auth.Session{}
	for name, o := range map[string]org{"A": e.orgA, "B": e.orgB} {
		adminID, operatorID := uuid.New(), uuid.New()
		testutil.Exec(t, pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Org '||$2::text)`, o.id, name)
		testutil.Exec(t, pool, `INSERT INTO sites (id, org_id, name) VALUES ($1, $3, 'Site A'), ($2, $3, 'Site B')`, o.siteA, o.siteB, o.id)
		testutil.Exec(t, pool, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`,
			adminID, o.id, adminID.String()+"@test.trazo")
		testutil.Exec(t, pool, `INSERT INTO users (id, org_id, site_id, name, role) VALUES ($1, $2, $3, 'Oscar', 'operator')`,
			operatorID, o.id, o.siteA)
		testutil.Exec(t, pool, `INSERT INTO products (id, org_id, sku, name, unit) VALUES ($1, $2, 'TOR-M6-20', 'Screw M6 x 20', 'unit')`,
			o.product, o.id)
		sessions["admin"+name] = auth.Session{UserID: adminID, OrgID: o.id, Role: auth.RoleAdmin}
		sessions["operator"+name] = auth.Session{UserID: operatorID, OrgID: o.id, Role: auth.RoleOperator, SiteID: &o.siteA}
	}
	sessions["devOnly"] = auth.Session{OrgID: e.orgA.id}

	e.hub = realtime.NewHub(0)
	t.Cleanup(e.hub.Close)
	svc := movements.NewService(movements.NewRepo(pool))
	svc.PublishTo(e.hub)
	mux := http.NewServeMux()
	movements.NewHandler(svc).Register(mux)
	realtime.NewHandler(e.hub, opts).Register(mux)
	e.srv = testutil.ServeAs(t, mux, sessions)
	return e
}

func newOrg() org {
	return org{id: uuid.New(), siteA: uuid.New(), siteB: uuid.New(), product: uuid.New()}
}

// dial opens a socket as one of the sessions. headers come in pairs.
func (e *testEnv) dial(t *testing.T, as string, headers ...string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	h := http.Header{testutil.HeaderTestAs: {as}}
	for i := 0; i+1 < len(headers); i += 2 {
		h.Set(headers[i], headers[i+1])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/ws"
	conn, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: h})
	if conn != nil {
		t.Cleanup(func() { conn.CloseNow() })
	}
	return conn, res, err
}

func (e *testEnv) mustDial(t *testing.T, as string) *websocket.Conn {
	t.Helper()
	conn, _, err := e.dial(t, as)
	if err != nil {
		t.Fatalf("dial as %s: %v", as, err)
	}
	return conn
}

// event is a "stock.changed" message as the browser receives it.
type event struct {
	Type string `json:"type"`
	Data struct {
		ProductID uuid.UUID `json:"product_id"`
		Type      string    `json:"type"`
		Levels    []struct {
			SiteID   uuid.UUID `json:"site_id"`
			Quantity float64   `json:"quantity"`
		} `json:"levels"`
	} `json:"data"`
}

func read(t *testing.T, conn *websocket.Conn) event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	typ, raw, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("reading the socket: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("expected a text message, got %v", typ)
	}
	var ev event
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatalf("the message is not JSON: %s", raw)
	}
	return ev
}

func (e *testEnv) record(t *testing.T, as string, o org, typ string, quantity float64, site uuid.UUID, key string) {
	t.Helper()
	status, body := testutil.RequestAs(t, e.srv.URL, as, http.MethodPost, "/movements", map[string]any{
		"product_id": o.product, "site_id": site, "type": typ, "quantity": quantity, "idempotency_key": key,
	})
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("recording a movement: status %d, body %v", status, body)
	}
}
