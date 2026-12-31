package alerts_test

import (
	"context"
	"slices"
	"testing"

	"github.com/kev289/trazo/api/internal/alerts"
)

// TestAlertOpensAtTheMinimumAndResolvesAbove walks one product through a
// whole cycle: fine, at the minimum, lower, back above, and low again.
func TestAlertOpensAtTheMinimumAndResolvesAbove(t *testing.T) {
	e := newTestEnv(t)

	e.move(t, "in", 10, e.siteA)
	e.check(t, e.siteA)
	e.expectNoActive(t, e.siteA)

	// At the minimum (5 of 5) already counts as low.
	e.move(t, "out", 5, e.siteA)
	e.check(t, e.siteA)
	first := e.expectActive(t, e.siteA)
	if first.quantity != 5 || first.min != productMin {
		t.Fatalf("unexpected alert %+v", first)
	}

	// Lower still: the same alert, with the new quantity.
	e.move(t, "out", 2, e.siteA)
	e.check(t, e.siteA)
	if a := e.expectActive(t, e.siteA); a.id != first.id || a.quantity != 3 {
		t.Fatalf("expected the same alert with quantity 3, got %+v", a)
	}

	// Checking again with nothing new changes nothing.
	e.check(t, e.siteA)

	// Back above the minimum: resolved by itself.
	e.move(t, "in", 10, e.siteA)
	e.check(t, e.siteA)
	e.expectNoActive(t, e.siteA)

	// Low again: a new alert, not the old one reopened.
	e.move(t, "out", 10, e.siteA)
	e.check(t, e.siteA)
	if a := e.expectActive(t, e.siteA); a.id == first.id {
		t.Fatal("a new drop must open a new alert")
	}
	if n := e.countAll(t, e.siteA); n != 2 {
		t.Fatalf("expected 2 alerts in the history, got %d", n)
	}

	want := []alerts.EventType{alerts.EventOpened, alerts.EventUpdated, alerts.EventResolved, alerts.EventOpened}
	if got := e.eventTypes(); !slices.Equal(got, want) {
		t.Fatalf("events %v, expected %v", got, want)
	}
}

// TestZeroMinimumNeverAlerts: a minimum of 0 means "no minimum", even with
// nothing in stock.
func TestZeroMinimumNeverAlerts(t *testing.T) {
	e := newTestEnv(t)
	e.exec(t, `UPDATE products SET min_stock = 0 WHERE id = $1`, e.product)
	e.move(t, "in", 1, e.siteA)
	e.move(t, "out", 1, e.siteA)
	e.check(t, e.siteA)
	e.expectNoActive(t, e.siteA)
}

// TestProductMinimumChangeChecksEverySite: raising the product's default
// minimum (a notification without a site) checks every site it is at.
func TestProductMinimumChangeChecksEverySite(t *testing.T) {
	e := newTestEnv(t)
	e.move(t, "in", 8, e.siteA)
	e.move(t, "in", 9, e.siteB)
	e.check(t, e.siteA)
	e.check(t, e.siteB)
	e.expectNoActive(t, e.siteA)
	e.expectNoActive(t, e.siteB)

	e.exec(t, `UPDATE products SET min_stock = 10 WHERE id = $1`, e.product)
	if err := e.worker.Check(context.Background(), alerts.Scope{OrgID: e.orgID, ProductID: &e.product}); err != nil {
		t.Fatal(err)
	}
	e.expectActive(t, e.siteA)
	e.expectActive(t, e.siteB)
}

// TestInactiveSiteResolvesItsAlerts: a deactivated site is not watched, so
// its alerts resolve; reactivating it opens them again.
func TestInactiveSiteResolvesItsAlerts(t *testing.T) {
	e := newTestEnv(t)
	e.move(t, "in", 2, e.siteB)
	e.check(t, e.siteB)
	e.expectActive(t, e.siteB)

	siteScope := alerts.Scope{OrgID: e.orgID, SiteID: &e.siteB}
	e.exec(t, `UPDATE sites SET active = false WHERE id = $1`, e.siteB)
	if err := e.worker.Check(context.Background(), siteScope); err != nil {
		t.Fatal(err)
	}
	e.expectNoActive(t, e.siteB)

	e.exec(t, `UPDATE sites SET active = true WHERE id = $1`, e.siteB)
	if err := e.worker.Check(context.Background(), siteScope); err != nil {
		t.Fatal(err)
	}
	e.expectActive(t, e.siteB)
}

// TestSweepFixesWhatNoNotificationReached: the stock changes while nothing is
// listening (the API was down). The sweep finds it, and a second sweep has
// nothing left to fix.
func TestSweepFixesWhatNoNotificationReached(t *testing.T) {
	e := newTestEnv(t)
	e.move(t, "in", 10, e.siteA)
	e.exec(t, `UPDATE stock_levels SET quantity = 1 WHERE product_id = $1 AND site_id = $2`, e.product, e.siteA)

	n, err := e.worker.Sweep(context.Background(), &e.orgID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected the sweep to fix 1 pair, got %d", n)
	}
	e.expectActive(t, e.siteA)

	if n, err := e.worker.Sweep(context.Background(), &e.orgID); err != nil || n != 0 {
		t.Fatalf("a second sweep should fix nothing, got %d (%v)", n, err)
	}
}
