// The listener: it holds one Postgres connection with LISTEN stock_changed
// and turns each notification into a Scope for the worker.
package alerts

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Channel is the Postgres channel the triggers of migration 0006 notify on.
// Any other module can LISTEN to it too (for example, to push live stock).
const Channel = "stock_changed"

const (
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
)

// Listener listens to Channel on a connection taken from the pool.
type Listener struct {
	pool *pgxpool.Pool
}

func NewListener(pool *pgxpool.Pool) *Listener {
	return &Listener{pool: pool}
}

// Listen blocks until ctx is canceled. It calls onNotify for every
// notification and onConnect each time it (re)connects. A notification sent
// while it was disconnected is lost, so onConnect should ask for a sweep.
//
// If the connection drops, it waits a little (1 s, then 2 s, 4 s... up to
// 30 s) and connects again.
func (l *Listener) Listen(ctx context.Context, onNotify func(Scope), onConnect func()) {
	backoff := minBackoff
	for ctx.Err() == nil {
		started := time.Now()
		err := l.listenOnce(ctx, onNotify, onConnect)
		if ctx.Err() != nil {
			return
		}
		// A connection that lasted a while starts the backoff over.
		if time.Since(started) > maxBackoff {
			backoff = minBackoff
		}
		log.Printf("alerts: listening to %s: %v (again in %s)", Channel, err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func (l *Listener) listenOnce(ctx context.Context, onNotify func(Scope), onConnect func()) error {
	pooled, err := l.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	// Hijack takes the connection out of the pool for good: it will carry a
	// LISTEN, so it is closed at the end instead of going back to the pool,
	// where another query could run on it.
	conn := pooled.Hijack()
	defer conn.Close(context.Background())

	if _, err := conn.Exec(ctx, "LISTEN "+Channel); err != nil {
		return err
	}
	if onConnect != nil {
		onConnect()
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		s, err := ParseScope(n.Payload)
		if err != nil {
			log.Printf("alerts: ignoring a notification: %v", err)
			continue
		}
		onNotify(s)
	}
}

// ParseScope reads the JSON payload of a stock_changed notification.
func ParseScope(payload string) (Scope, error) {
	var s Scope
	if err := json.Unmarshal([]byte(payload), &s); err != nil {
		return Scope{}, fmt.Errorf("payload %q: %w", payload, err)
	}
	if s.OrgID == uuid.Nil {
		return Scope{}, fmt.Errorf("payload %q has no org_id", payload)
	}
	return s, nil
}
