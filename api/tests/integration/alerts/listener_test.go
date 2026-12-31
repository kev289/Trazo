package alerts_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/alerts"
	"github.com/kev289/trazo/api/internal/realtime"
)

// listen starts a Listener for the test and returns the scopes of this
// test's organization as they arrive. It waits until LISTEN is in place.
func (e *testEnv) listen(t *testing.T) <-chan alerts.Scope {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	scopes := make(chan alerts.Scope, 64)
	ready := make(chan struct{})
	var once sync.Once
	var wg sync.WaitGroup
	wg.Go(func() {
		alerts.NewListener(e.pool).Listen(ctx, func(s alerts.Scope) {
			// Other test packages share the database: keep only ours.
			if s.OrgID == e.orgID {
				scopes <- s
			}
		}, func() { once.Do(func() { close(ready) }) })
	})
	t.Cleanup(func() { cancel(); wg.Wait() })

	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("the listener did not connect")
	}
	return scopes
}

// next waits for the next scope that matches, skipping others (a movement
// also notifies the insert of its stock row).
func next(t *testing.T, scopes <-chan alerts.Scope, match func(alerts.Scope) bool) alerts.Scope {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case s := <-scopes:
			if match(s) {
				return s
			}
		case <-timeout:
			t.Fatal("no matching notification arrived")
		}
	}
}

func is(id *uuid.UUID, want uuid.UUID) bool { return id != nil && *id == want }

// TestTriggersNotifyAndTheCheckOpensTheAlert: end to end. A committed
// movement reaches the listener through the trigger, and checking that scope
// opens the alert, as the worker does in production.
func TestTriggersNotifyAndTheCheckOpensTheAlert(t *testing.T) {
	e := newTestEnv(t)
	scopes := e.listen(t)

	e.move(t, "in", 3, e.siteA)
	s := next(t, scopes, func(s alerts.Scope) bool { return is(s.ProductID, e.product) && is(s.SiteID, e.siteA) })
	if err := e.worker.Check(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	e.expectActive(t, e.siteA)

	// The product's default minimum: a scope without a site.
	e.exec(t, `UPDATE products SET min_stock = 7 WHERE id = $1`, e.product)
	next(t, scopes, func(s alerts.Scope) bool { return is(s.ProductID, e.product) && s.SiteID == nil })

	// A site deactivated: a scope without a product.
	e.exec(t, `UPDATE sites SET active = false WHERE id = $1`, e.siteB)
	next(t, scopes, func(s alerts.Scope) bool { return s.ProductID == nil && is(s.SiteID, e.siteB) })
}

// TestRolledBackChangeSendsNothing: Postgres only delivers a notification
// when its transaction commits.
func TestRolledBackChangeSendsNothing(t *testing.T) {
	e := newTestEnv(t)
	e.move(t, "in", 10, e.siteA)
	scopes := e.listen(t)

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE stock_levels SET quantity = 1 WHERE product_id = $1 AND site_id = $2`, e.product, e.siteA); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case s := <-scopes:
		t.Fatalf("a rolled-back change sent %+v", s)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestAlertReachesTheScreensOfItsSite: with the real hub, an alert at site A
// reaches a screen of site A and an admin's screen, and not one of site B.
func TestAlertReachesTheScreensOfItsSite(t *testing.T) {
	e := newTestEnv(t)
	hub := realtime.NewHub(0)
	t.Cleanup(hub.Close)
	worker := alerts.NewWorker(alerts.NewRepo(e.pool), alerts.NewBroadcastNotifier(hub), alerts.Config{SweepEvery: -1})

	siteA, err := hub.Subscribe(e.orgID, &e.siteA)
	if err != nil {
		t.Fatal(err)
	}
	siteB, _ := hub.Subscribe(e.orgID, &e.siteB)
	admin, _ := hub.Subscribe(e.orgID, nil)

	e.move(t, "in", 2, e.siteA)
	if err := worker.Check(context.Background(), alerts.Scope{OrgID: e.orgID, ProductID: &e.product, SiteID: &e.siteA}); err != nil {
		t.Fatal(err)
	}

	for name, sub := range map[string]*realtime.Subscriber{"site A": siteA, "admin": admin} {
		select {
		case raw := <-sub.Messages():
			var msg struct {
				Type string `json:"type"`
				Data struct {
					SiteID   string  `json:"site_id"`
					Quantity float64 `json:"quantity"`
				} `json:"data"`
			}
			if err := json.Unmarshal(raw, &msg); err != nil {
				t.Fatal(err)
			}
			if msg.Type != "alert.opened" || msg.Data.SiteID != e.siteA.String() || msg.Data.Quantity != 2 {
				t.Fatalf("%s got %s", name, raw)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s got no event", name)
		}
	}
	select {
	case raw := <-siteB.Messages():
		t.Fatalf("site B should get nothing, got %s", raw)
	default:
	}
}
