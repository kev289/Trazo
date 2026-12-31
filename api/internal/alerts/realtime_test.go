package alerts

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/realtime"
)

type fakeBroadcaster struct{ events []realtime.Event }

func (f *fakeBroadcaster) Publish(_ context.Context, e realtime.Event) error {
	f.events = append(f.events, e)
	return nil
}

// TestBroadcastNotifierScopesToTheSite: an alert event goes to the alert's
// organization and site only, with the alert's numbers.
func TestBroadcastNotifierScopesToTheSite(t *testing.T) {
	b := &fakeBroadcaster{}
	alert := StockAlert{ID: uuid.New(), OrgID: uuid.New(), ProductID: uuid.New(), SiteID: uuid.New(), Quantity: 3, MinStock: 5}

	NewBroadcastNotifier(b).AlertChanged(context.Background(), Event{Type: EventOpened, Alert: alert})

	if len(b.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(b.events))
	}
	e := b.events[0]
	if e.OrgID != alert.OrgID || e.Type != "alert.opened" || len(e.SiteIDs) != 1 || e.SiteIDs[0] != alert.SiteID {
		t.Fatalf("unexpected event %+v", e)
	}
	data, ok := e.Data.(AlertChanged)
	if !ok || data.AlertID != alert.ID || data.ProductID != alert.ProductID || data.Quantity != 3 || data.MinStock != 5 {
		t.Fatalf("unexpected data %+v", e.Data)
	}
}
