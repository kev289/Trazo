// Events that the movements module sends to the open screens (see the
// realtime package). They are published only after the transaction commits,
// and never for a replayed idempotency key, because then nothing changed.
package movements

import (
	"context"
	"log"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/realtime"
)

// EventStockChanged is sent when a movement or a transfer changes the stock.
const EventStockChanged = "stock.changed"

// StockChanged is the data of a "stock.changed" event.
//
// It carries the same stock numbers that GET /products/{id} already shows to
// every user of the organization, and nothing about who recorded the movement
// or why (the history keeps that, with its own permission rules). That is why
// the event goes to the whole organization and not only to the sites involved.
type StockChanged struct {
	ProductID uuid.UUID   `json:"product_id"`
	Type      string      `json:"type"` // the movement type: in, out, adjustment or transfer
	Levels    []SiteStock `json:"levels"`
}

// SiteStock is how much of the product there is at a site after the change.
type SiteStock struct {
	SiteID   uuid.UUID `json:"site_id"`
	Quantity float64   `json:"quantity"`
}

// PublishTo makes the service send its events to b. Without it the service
// sends none (the tests of other modules do not need them).
func (s *Service) PublishTo(b realtime.Broadcaster) {
	s.events = b
}

func (s *Service) publish(ctx context.Context, orgID uuid.UUID, data StockChanged) {
	if s.events == nil {
		return
	}
	// WithoutCancel: the movement is already committed. If the person closes
	// the page right now and the request is canceled, the other screens must
	// still hear about it.
	err := s.events.Publish(context.WithoutCancel(ctx), realtime.Event{
		OrgID: orgID,
		Type:  EventStockChanged,
		Data:  data,
	})
	if err != nil {
		// The movement stays recorded; the screens catch up when they refetch.
		log.Printf("movements: publishing %s: %v", EventStockChanged, err)
	}
}
