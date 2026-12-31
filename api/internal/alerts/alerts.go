// Package alerts watches the stock and opens an alert when a product is at or
// below its minimum at a site.
//
// How the pieces fit together:
//
//		movement commits ──► trigger pg_notify("stock_changed") ──► Listener
//		                                                              │ Signal
//		ticker (every few minutes) ──► Sweep ──────────┐              ▼
//		                                               └──────────► Worker ──► Repo.Evaluate
//		                                                                          │
//		                                                     opens / refreshes / resolves the
//		                                                     alert, and tells the Notifier
//
//	  - The rule of when a stock is low lives in the database
//	    (stock_below_minimum, migration 0006): the site is active, the minimum
//	    is above 0 and the quantity is at or below it. The minimum that applies
//	    is the site's (stock_levels.min_quantity) or else the product's
//	    (products.min_stock).
//	  - There is at most one active alert per product + site (a partial unique
//	    index), and every check of a product + site locks its stock row, so
//	    parallel movements, two workers or two copies of the API never open the
//	    same alert twice.
//	  - An alert resolves itself when the stock goes back above the minimum.
//	    People can only acknowledge it ("I saw it"); it stays active until the
//	    stock is fixed.
//
// The handler (GET /alerts, POST /alerts/{id}/acknowledge) only reads and
// acknowledges; the worker is the only one that opens and resolves alerts.
package alerts

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Scope is what a notification says changed. A nil ProductID means "every
// product" (a site was deactivated) and a nil SiteID "every site" (a
// product's default minimum changed).
type Scope struct {
	OrgID     uuid.UUID  `json:"org_id"`
	ProductID *uuid.UUID `json:"product_id"`
	SiteID    *uuid.UUID `json:"site_id"`
}

// exact says whether the scope names one product at one site.
func (s Scope) exact() bool { return s.ProductID != nil && s.SiteID != nil }

// StockAlert is an alert as the worker sees it, and as it goes to a Notifier.
type StockAlert struct {
	ID             uuid.UUID  `json:"id"`
	OrgID          uuid.UUID  `json:"org_id"`
	ProductID      uuid.UUID  `json:"product_id"`
	SiteID         uuid.UUID  `json:"site_id"`
	Quantity       float64    `json:"quantity"`
	MinStock       float64    `json:"min_stock"`
	OpenedAt       time.Time  `json:"opened_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	ResolvedAt     *time.Time `json:"resolved_at"`
}

// EventType says what happened to an alert.
type EventType string

const (
	EventOpened   EventType = "opened"   // the stock dropped to or below the minimum
	EventUpdated  EventType = "updated"  // still low, but the quantity or the minimum changed
	EventResolved EventType = "resolved" // the stock went back above the minimum
)

// Event is one change of an alert.
type Event struct {
	Type  EventType  `json:"type"`
	Alert StockAlert `json:"alert"`
}

// Notifier receives every change of an alert after it is saved. It is the
// seam for real-time notices: the WebSocket hub can implement it and push the
// event to the organization's screens (Event.Alert.OrgID says which ones).
//
// AlertChanged is called from the worker's goroutine, so it must not block:
// hand the event to a channel or a goroutine and return.
type Notifier interface {
	AlertChanged(ctx context.Context, e Event)
}

// NopNotifier ignores every event (no real-time notices yet; the screens poll).
type NopNotifier struct{}

func (NopNotifier) AlertChanged(context.Context, Event) {}

// NotifierFunc lets a plain function be a Notifier.
type NotifierFunc func(ctx context.Context, e Event)

func (f NotifierFunc) AlertChanged(ctx context.Context, e Event) { f(ctx, e) }

// action is what a check has to do with the alert of a product + site.
type action int

const (
	actionNone    action = iota
	actionOpen           // low and no active alert
	actionRefresh        // low and the active alert has an old quantity or minimum
	actionResolve        // not low any more, and there is an active alert
)

// current is the active alert of a product + site, if there is one.
type current struct {
	exists   bool
	quantity float64
	minStock float64
}

// decide says what to do, given whether the stock is low now (below), what
// it is now (quantity, minStock) and the active alert (alert).
func decide(below bool, quantity, minStock float64, alert current) action {
	switch {
	case below && !alert.exists:
		return actionOpen
	case below && (alert.quantity != quantity || alert.minStock != minStock):
		return actionRefresh
	case !below && alert.exists:
		return actionResolve
	default:
		return actionNone
	}
}
