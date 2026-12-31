// Alert events for the open screens (see the realtime package).
package alerts

import (
	"context"
	"log"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/realtime"
)

// Event types sent over the WebSocket: "alert.opened", "alert.updated" and
// "alert.resolved" (the Type of the Event, with "alert." in front).
const eventPrefix = "alert."

// AlertChanged is the data of an alert event. It carries what the alerts list
// already shows, so the screen only has to refetch GET /alerts.
type AlertChanged struct {
	AlertID   uuid.UUID `json:"alert_id"`
	ProductID uuid.UUID `json:"product_id"`
	SiteID    uuid.UUID `json:"site_id"`
	Quantity  float64   `json:"quantity"`
	MinStock  float64   `json:"min_stock"`
}

// broadcastNotifier is the Notifier that pushes each alert change to the
// realtime hub.
type broadcastNotifier struct {
	b realtime.Broadcaster
}

// NewBroadcastNotifier sends every alert change to the open screens of its
// organization that can see its site: the users of that site and the admins
// of every site (the same people GET /alerts shows the alert to).
func NewBroadcastNotifier(b realtime.Broadcaster) Notifier {
	return broadcastNotifier{b: b}
}

func (n broadcastNotifier) AlertChanged(ctx context.Context, e Event) {
	err := n.b.Publish(context.WithoutCancel(ctx), realtime.Event{
		OrgID:   e.Alert.OrgID,
		Type:    eventPrefix + string(e.Type),
		SiteIDs: []uuid.UUID{e.Alert.SiteID},
		Data: AlertChanged{
			AlertID:   e.Alert.ID,
			ProductID: e.Alert.ProductID,
			SiteID:    e.Alert.SiteID,
			Quantity:  e.Alert.Quantity,
			MinStock:  e.Alert.MinStock,
		},
	})
	if err != nil {
		// The alert is saved; the screens catch up on their next poll.
		log.Printf("alerts: publishing %s: %v", eventPrefix+string(e.Type), err)
	}
}
