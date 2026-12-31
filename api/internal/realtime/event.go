// Package realtime pushes events from the API to the screens that are open,
// over WebSockets, so they update without reloading.
//
// How it fits together:
//
//	movements.Service --Publish--> Broadcaster (Hub) --fan out per org--> GET /ws --> browser
//
// The modules that produce events (movements today; stock alerts and the v3
// comments later) only know the Broadcaster interface. They never touch a
// connection. The Hub is the in-process Broadcaster: it is enough while the
// API runs as a single copy. With several copies behind a load balancer, a
// movement recorded on copy A must also reach the screens connected to copy B;
// see docs/tech-stack.md ("Realtime across several API copies") for the plan
// with Postgres LISTEN/NOTIFY, which can be added behind the same interface.
package realtime

import (
	"context"

	"github.com/google/uuid"
)

// Event is one message for the open screens of an organization.
type Event struct {
	// OrgID is the organization the event belongs to. It is never sent to
	// another organization's screens.
	OrgID uuid.UUID
	// Type names the event, as "<subject>.<what happened>": "stock.changed".
	// The frontend ignores types it does not know, so a new type never breaks
	// an older screen.
	Type string
	// SiteIDs narrows the audience to the users of those sites (and to the
	// admins of every site). Empty means everyone in the organization.
	SiteIDs []uuid.UUID
	// Data is the body of the event; it is sent as JSON.
	Data any
}

// message is what travels over the socket: {"type": "...", "data": {...}}.
type message struct {
	Type string `json:"type"`
	Data any    `json:"data,omitempty"`
}

// Broadcaster delivers events to the open screens. Publish must be called
// only after the change is committed: a screen that refetches when it gets
// the event has to find the new data already there.
//
// Publish must not block on slow screens. An error means the event could not
// be sent at all (it could not be encoded, or the hub is closed); it never
// undoes the change that caused it.
type Broadcaster interface {
	Publish(ctx context.Context, e Event) error
}

// Discard is a Broadcaster that sends nothing. Useful in tests and for
// modules wired without realtime.
type Discard struct{}

func (Discard) Publish(context.Context, Event) error { return nil }
