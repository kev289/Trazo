package movements

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/realtime"
)

// fakeBroadcaster remembers the events the service published.
type fakeBroadcaster struct {
	events []realtime.Event
	err    error
}

func (f *fakeBroadcaster) Publish(ctx context.Context, e realtime.Event) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.events = append(f.events, e)
	return f.err
}

// eventStore is a store that answers like the real one would.
type eventStore struct {
	fakeStore
	replayed bool
	err      error
}

func (s *eventStore) Record(_ context.Context, _ uuid.UUID, m newMovement) (Result, error) {
	if s.err != nil {
		return Result{}, s.err
	}
	return Result{
		Movement: Movement{ProductID: m.ProductID, SiteID: m.SiteID, Type: m.Type, Quantity: m.Quantity},
		Stock:    8,
		Replayed: s.replayed,
	}, nil
}

func (s *eventStore) Transfer(_ context.Context, _ uuid.UUID, t newTransfer) (TransferResult, error) {
	if s.err != nil {
		return TransferResult{}, s.err
	}
	return TransferResult{FromStock: 3, ToStock: 7, Replayed: s.replayed}, nil
}

func TestRecordPublishesTheNewStock(t *testing.T) {
	events := &fakeBroadcaster{}
	svc := &Service{store: &eventStore{}, events: events}
	org := uuid.New()
	in := validOut()

	if _, err := svc.Record(context.Background(), org, admin, in); err != nil {
		t.Fatal(err)
	}
	if len(events.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events.events))
	}
	e := events.events[0]
	data, ok := e.Data.(StockChanged)
	if e.OrgID != org || e.Type != EventStockChanged || !ok {
		t.Fatalf("unexpected event %+v", e)
	}
	if data.ProductID != in.ProductID || data.Type != TypeOut || len(data.Levels) != 1 ||
		data.Levels[0] != (SiteStock{SiteID: siteA, Quantity: 8}) {
		t.Fatalf("unexpected data %+v", data)
	}
	if len(e.SiteIDs) != 0 {
		t.Fatalf("stock events go to the whole organization, got sites %v", e.SiteIDs)
	}
}

func TestTransferPublishesOneEventWithBothSites(t *testing.T) {
	events := &fakeBroadcaster{}
	svc := &Service{store: &eventStore{}, events: events}
	product := uuid.New()

	_, err := svc.Transfer(context.Background(), uuid.New(), admin, TransferInput{
		ProductID: product, FromSiteID: &siteA, ToSiteID: siteB, Quantity: 2, IdempotencyKey: key,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events.events))
	}
	data := events.events[0].Data.(StockChanged)
	want := []SiteStock{{SiteID: siteA, Quantity: 3}, {SiteID: siteB, Quantity: 7}}
	if data.ProductID != product || data.Type != TypeTransfer || len(data.Levels) != 2 ||
		data.Levels[0] != want[0] || data.Levels[1] != want[1] {
		t.Fatalf("unexpected data %+v", data)
	}
}

func TestNothingIsPublishedForAReplayOrAFailure(t *testing.T) {
	cases := map[string]*eventStore{
		"replayed key": {replayed: true},
		"store error":  {err: &InsufficientStockError{Available: 1}},
	}
	for name, store := range cases {
		t.Run(name, func(t *testing.T) {
			events := &fakeBroadcaster{}
			svc := &Service{store: store, events: events}
			svc.Record(context.Background(), uuid.New(), admin, validOut())
			svc.Transfer(context.Background(), uuid.New(), admin, TransferInput{
				ProductID: uuid.New(), FromSiteID: &siteA, ToSiteID: siteB, Quantity: 1, IdempotencyKey: key,
			})
			if len(events.events) != 0 {
				t.Fatalf("expected no events, got %+v", events.events)
			}
		})
	}
}

func TestInvalidInputPublishesNothing(t *testing.T) {
	events := &fakeBroadcaster{}
	svc := &Service{store: &eventStore{}, events: events}
	in := validOut()
	in.Quantity = 0
	if _, err := svc.Record(context.Background(), uuid.New(), admin, in); err == nil {
		t.Fatal("expected a validation error")
	}
	if len(events.events) != 0 {
		t.Fatalf("expected no events, got %+v", events.events)
	}
}

func TestAPublishErrorDoesNotFailTheMovement(t *testing.T) {
	events := &fakeBroadcaster{err: errors.New("hub closed")}
	svc := &Service{store: &eventStore{}, events: events}
	if _, err := svc.Record(context.Background(), uuid.New(), admin, validOut()); err != nil {
		t.Fatalf("the movement must succeed even if the event fails: %v", err)
	}
}

func TestACanceledRequestStillPublishes(t *testing.T) {
	events := &fakeBroadcaster{}
	svc := &Service{store: &eventStore{}, events: events}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the person closed the page right after the commit
	if _, err := svc.Record(ctx, uuid.New(), admin, validOut()); err != nil {
		t.Fatal(err)
	}
	if len(events.events) != 1 {
		t.Fatal("the event was lost because the request was canceled")
	}
}
