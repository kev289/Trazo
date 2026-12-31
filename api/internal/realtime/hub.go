package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"github.com/google/uuid"
)

// DefaultBufferSize is how many messages a screen can have waiting before it
// is considered too slow and disconnected.
const DefaultBufferSize = 64

var (
	// ErrHubClosed is returned by Subscribe and Publish once the hub is
	// closed (the server is shutting down).
	ErrHubClosed = errors.New("the realtime hub is closed")
	// ErrSlowSubscriber is why a subscriber was dropped when its buffer filled up.
	ErrSlowSubscriber = errors.New("the subscriber was too slow and was disconnected")
)

// Hub is the in-process Broadcaster: it keeps the open connections grouped by
// organization and copies each event to the ones that should get it.
//
// A slow screen (a phone on a bad network) never slows down the others or the
// request that published: each subscriber has a bounded buffer, and when it
// is full the subscriber is disconnected instead of waiting for it. Dropping
// just that one message would leave the screen showing a wrong stock without
// knowing it; a disconnect is visible, and when the screen reconnects it
// refetches everything (see web/src/features/live/useLiveUpdates.ts).
type Hub struct {
	mu         sync.RWMutex
	orgs       map[uuid.UUID]map[*Subscriber]struct{}
	closed     bool
	bufferSize int
}

// NewHub builds a hub whose subscribers can hold bufferSize waiting messages
// (DefaultBufferSize if it is 0 or less).
func NewHub(bufferSize int) *Hub {
	if bufferSize <= 0 {
		bufferSize = DefaultBufferSize
	}
	return &Hub{orgs: map[uuid.UUID]map[*Subscriber]struct{}{}, bufferSize: bufferSize}
}

// Subscriber is one open connection, as the hub sees it.
type Subscriber struct {
	orgID  uuid.UUID
	siteID *uuid.UUID // nil: admin of every site, gets the events of every site

	send chan []byte   // encoded messages waiting to be written
	done chan struct{} // closed when the hub drops the subscriber
	once sync.Once
	err  error // why it was dropped; set before done is closed
}

// Messages are the encoded messages to write to the connection, in the order
// they were published.
func (s *Subscriber) Messages() <-chan []byte { return s.send }

// Done is closed when the hub drops the subscriber (too slow, or the hub was
// closed). The connection should then be closed.
func (s *Subscriber) Done() <-chan struct{} { return s.done }

// Err says why the subscriber was dropped; only valid after Done is closed.
func (s *Subscriber) Err() error {
	<-s.done
	return s.err
}

func (s *Subscriber) drop(err error) {
	s.once.Do(func() {
		s.err = err
		close(s.done)
	})
}

// wants says whether the subscriber should get an event narrowed to sites.
func (s *Subscriber) wants(sites []uuid.UUID) bool {
	return len(sites) == 0 || s.siteID == nil || slices.Contains(sites, *s.siteID)
}

// Subscribe registers a connection of an organization. siteID is the user's
// site, or nil for an admin of every site. Always call Unsubscribe when the
// connection ends.
func (h *Hub) Subscribe(orgID uuid.UUID, siteID *uuid.UUID) (*Subscriber, error) {
	s := &Subscriber{
		orgID:  orgID,
		siteID: siteID,
		send:   make(chan []byte, h.bufferSize),
		done:   make(chan struct{}),
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrHubClosed
	}
	if h.orgs[orgID] == nil {
		h.orgs[orgID] = map[*Subscriber]struct{}{}
	}
	h.orgs[orgID][s] = struct{}{}
	return s, nil
}

// Unsubscribe removes the connection. Calling it twice is harmless.
func (h *Hub) Unsubscribe(s *Subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if subs := h.orgs[s.orgID]; subs != nil {
		delete(subs, s)
		if len(subs) == 0 {
			delete(h.orgs, s.orgID)
		}
	}
	s.drop(nil)
}

// Publish sends the event to the organization's subscribers that should get
// it. It never blocks: a subscriber with a full buffer is dropped.
func (h *Hub) Publish(_ context.Context, e Event) error {
	// Encoded once, whatever the number of screens.
	payload, err := json.Marshal(message{Type: e.Type, Data: e.Data})
	if err != nil {
		return err
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return ErrHubClosed
	}
	for s := range h.orgs[e.OrgID] {
		if !s.wants(e.SiteIDs) {
			continue
		}
		select {
		case <-s.done:
			// Already dropped; its connection is on its way out.
		case s.send <- payload:
		default:
			s.drop(ErrSlowSubscriber)
		}
	}
	return nil
}

// Close drops every subscriber, so their connections close with "going away",
// and refuses new ones. The server calls it when it shuts down
// (http.Server.RegisterOnShutdown): Shutdown does not wait for WebSockets,
// because they are no longer ordinary HTTP connections.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for _, subs := range h.orgs {
		for s := range subs {
			s.drop(ErrHubClosed)
		}
	}
	h.orgs = map[uuid.UUID]map[*Subscriber]struct{}{}
}

// Count says how many connections an organization has open.
func (h *Hub) Count(orgID uuid.UUID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.orgs[orgID])
}
