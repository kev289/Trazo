package realtime_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/realtime"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestAMovementReachesItsOrganizationAndNoOther(t *testing.T) {
	e := newTestEnv(t, realtime.Options{})
	adminA, operatorA, adminB := e.mustDial(t, "adminA"), e.mustDial(t, "operatorA"), e.mustDial(t, "adminB")

	// An "in" at site B of organization A. The operator of site A gets it too:
	// the product screen already shows every site's stock to every role.
	e.record(t, "adminA", e.orgA, "in", 5, e.orgA.siteB, uuid.NewString())
	for name, conn := range map[string]*websocket.Conn{"adminA": adminA, "operatorA": operatorA} {
		ev := read(t, conn)
		if ev.Type != "stock.changed" || ev.Data.ProductID != e.orgA.product || ev.Data.Type != "in" ||
			len(ev.Data.Levels) != 1 || ev.Data.Levels[0].SiteID != e.orgA.siteB || ev.Data.Levels[0].Quantity != 5 {
			t.Fatalf("%s got an unexpected event %+v", name, ev)
		}
	}

	// Organization B records its own movement. The first thing its socket
	// receives must be that one: A's movement never reached it.
	e.record(t, "adminB", e.orgB, "in", 2, e.orgB.siteA, uuid.NewString())
	if ev := read(t, adminB); ev.Data.ProductID != e.orgB.product || ev.Data.Levels[0].Quantity != 2 {
		t.Fatalf("organization B got another organization's event: %+v", ev)
	}
}

func TestATransferSendsOneEventWithBothSites(t *testing.T) {
	e := newTestEnv(t, realtime.Options{})
	conn := e.mustDial(t, "adminA")
	e.record(t, "adminA", e.orgA, "in", 10, e.orgA.siteA, uuid.NewString())
	read(t, conn)

	status, body := testutil.RequestAs(t, e.srv.URL, "adminA", http.MethodPost, "/transfers", map[string]any{
		"product_id": e.orgA.product, "from_site_id": e.orgA.siteA, "to_site_id": e.orgA.siteB,
		"quantity": 4, "idempotency_key": uuid.NewString(),
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)

	ev := read(t, conn)
	if ev.Data.Type != "transfer" || len(ev.Data.Levels) != 2 {
		t.Fatalf("unexpected event %+v", ev)
	}
	got := map[uuid.UUID]float64{ev.Data.Levels[0].SiteID: ev.Data.Levels[0].Quantity, ev.Data.Levels[1].SiteID: ev.Data.Levels[1].Quantity}
	if got[e.orgA.siteA] != 6 || got[e.orgA.siteB] != 4 {
		t.Fatalf("expected 6 at site A and 4 at site B, got %v", got)
	}
}

func TestARetryWithTheSameKeyPublishesNothing(t *testing.T) {
	e := newTestEnv(t, realtime.Options{})
	conn := e.mustDial(t, "adminA")
	key := uuid.NewString()

	e.record(t, "adminA", e.orgA, "in", 3, e.orgA.siteA, key)
	read(t, conn)
	e.record(t, "adminA", e.orgA, "in", 3, e.orgA.siteA, key) // replayed: nothing changed
	e.record(t, "adminA", e.orgA, "in", 1, e.orgA.siteA, uuid.NewString())

	// The next event is the new movement (stock 4), not a copy of the retry.
	if ev := read(t, conn); ev.Data.Levels[0].Quantity != 4 {
		t.Fatalf("expected the stock after the new movement (4), got %+v", ev)
	}
}

func TestAFailedMovementPublishesNothing(t *testing.T) {
	e := newTestEnv(t, realtime.Options{})
	conn := e.mustDial(t, "adminA")

	// No stock yet: a stock out is refused with 409 and must not be announced.
	status, body := testutil.RequestAs(t, e.srv.URL, "adminA", http.MethodPost, "/movements", map[string]any{
		"product_id": e.orgA.product, "site_id": e.orgA.siteA, "type": "out", "quantity": 1, "idempotency_key": uuid.NewString(),
	})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	e.record(t, "adminA", e.orgA, "in", 2, e.orgA.siteA, uuid.NewString())

	if ev := read(t, conn); ev.Data.Type != "in" || ev.Data.Levels[0].Quantity != 2 {
		t.Fatalf("expected only the successful movement, got %+v", ev)
	}
}

func TestTheHandshakeNeedsASignedInUser(t *testing.T) {
	e := newTestEnv(t, realtime.Options{})
	for _, as := range []string{"", "devOnly"} {
		_, res, err := e.dial(t, as)
		if err == nil || res == nil || res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("as %q: expected 401, got %v (%v)", as, res, err)
		}
	}
	if e.hub.Count(e.orgA.id) != 0 {
		t.Fatal("a refused handshake left a connection in the hub")
	}
}

func TestTheHandshakeRefusesForeignOrigins(t *testing.T) {
	e := newTestEnv(t, realtime.Options{OriginPatterns: []string{"app.trazo.test"}})

	_, res, err := e.dial(t, "adminA", "Origin", "https://evil.example")
	if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for a foreign origin, got %v (%v)", res, err)
	}
	if _, _, err := e.dial(t, "adminA", "Origin", "https://app.trazo.test"); err != nil {
		t.Fatalf("the app's own origin was refused: %v", err)
	}
}

func TestClosingTheHubSaysGoingAway(t *testing.T) {
	e := newTestEnv(t, realtime.Options{})
	conn := e.mustDial(t, "adminA")
	e.hub.Close()
	expectClose(t, conn, websocket.StatusGoingAway)
}

func TestAConnectionIsClosedAfterItsMaxLifetime(t *testing.T) {
	e := newTestEnv(t, realtime.Options{MaxLifetime: 200 * time.Millisecond})
	conn := e.mustDial(t, "adminA")
	expectClose(t, conn, websocket.StatusGoingAway)
	waitFor(t, func() bool { return e.hub.Count(e.orgA.id) == 0 })
}

func TestADataMessageFromTheBrowserClosesTheConnection(t *testing.T) {
	e := newTestEnv(t, realtime.Options{})
	conn := e.mustDial(t, "adminA")
	if err := conn.Write(context.Background(), websocket.MessageText, []byte(`{"hello":1}`)); err != nil {
		t.Fatal(err)
	}
	expectClose(t, conn, websocket.StatusPolicyViolation)
}

func TestPingsKeepAnIdleConnectionOpen(t *testing.T) {
	e := newTestEnv(t, realtime.Options{PingInterval: 50 * time.Millisecond})
	conn := e.mustDial(t, "adminA")
	// The client must be reading for pongs to go back; Read does that.
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	go func() {
		time.Sleep(300 * time.Millisecond)
		// RequestAs reports with t.Errorf, which is safe from a goroutine.
		testutil.RequestAs(t, e.srv.URL, "adminA", http.MethodPost, "/movements", map[string]any{
			"product_id": e.orgA.product, "site_id": e.orgA.siteA, "type": "in", "quantity": 1, "idempotency_key": uuid.NewString(),
		})
	}()
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("the idle connection did not survive several pings: %v", err)
	}
}

func expectClose(t *testing.T, conn *websocket.Conn, want websocket.StatusCode) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _, err := conn.Read(ctx)
	if got := websocket.CloseStatus(err); got != want {
		t.Fatalf("expected close status %v, got %v (%v)", want, got, err)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
