package realtime

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// Defaults of a connection. Options can change them (the tests make them short).
const (
	// DefaultPingInterval: how often the server checks that the screen is
	// still there. A phone that lost signal does not close the socket; without
	// a ping the server would keep it open for a long time.
	DefaultPingInterval = 25 * time.Second
	// DefaultWriteTimeout: how long a write or a ping may take before the
	// connection is given up as dead.
	DefaultWriteTimeout = 10 * time.Second
	// DefaultMaxLifetime: a connection is closed after this long, and the
	// screen reconnects at once. The session is checked only when the socket
	// opens, so this bounds how long a logged-out or deactivated user keeps
	// getting events.
	DefaultMaxLifetime = 30 * time.Minute
)

// Options of the handler. A zero value takes the default.
type Options struct {
	// OriginPatterns are the hosts the browser may connect from, as
	// "app.example.com" or "localhost:5173". The session goes in a cookie, so
	// without this check any page on the internet could open a socket with the
	// user's cookie and read their stock (cross-site WebSocket hijacking).
	// Clients that send no Origin header (not a browser) are let through: they
	// still need the cookie.
	OriginPatterns []string
	PingInterval   time.Duration
	WriteTimeout   time.Duration
	MaxLifetime    time.Duration
}

// Handler serves GET /ws.
type Handler struct {
	hub  *Hub
	opts Options
}

func NewHandler(hub *Hub, opts Options) *Handler {
	if opts.PingInterval <= 0 {
		opts.PingInterval = DefaultPingInterval
	}
	if opts.WriteTimeout <= 0 {
		opts.WriteTimeout = DefaultWriteTimeout
	}
	if opts.MaxLifetime <= 0 {
		opts.MaxLifetime = DefaultMaxLifetime
	}
	return &Handler{hub: hub, opts: opts}
}

// Register adds the route to the protected mux: the auth middleware has
// already checked the session cookie when the handshake reaches here.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /ws", h.serve)
}

// GET /ws
//
// Opens a WebSocket that only sends: the server writes events
// ({"type": "stock.changed", "data": {...}}) and the browser only listens.
// Any data message from the browser closes the connection.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	// A real user is needed: the X-Org-ID shortcut of dev mode is not enough,
	// and a browser cannot send that header on a WebSocket anyway.
	session, ok := auth.SessionFrom(r.Context())
	if !ok || session.UserID == uuid.Nil || session.OrgID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", auth.ErrNoSession.Error())
		return
	}

	// Subscribe before the handshake, so no event is lost between "the
	// socket is open" and "the hub knows about it".
	sub, err := h.hub.Subscribe(session.OrgID, session.SiteID)
	if err != nil {
		httpjson.WriteError(w, http.StatusServiceUnavailable, "shutting_down", "the server is restarting, try again")
		return
	}
	defer h.hub.Unsubscribe(sub)

	// The server's ReadTimeout and WriteTimeout are meant for ordinary
	// requests; they would cut a socket that stays open for minutes. They are
	// cleared for this connection only (pings take care of dead ones).
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.opts.OriginPatterns})
	if err != nil {
		// Accept has already answered (403 for a foreign origin, 426 for a
		// request that is not a WebSocket).
		return
	}
	defer conn.CloseNow()

	// CloseRead reads (and discards) in the background, which is what lets
	// pongs and the close frame arrive. ctx ends when the browser leaves.
	ctx := conn.CloseRead(context.Background())
	h.pump(ctx, conn, sub)
}

// pump writes the subscriber's messages and the pings until something ends
// the connection.
func (h *Handler) pump(ctx context.Context, conn *websocket.Conn, sub *Subscriber) {
	ping := time.NewTicker(h.opts.PingInterval)
	defer ping.Stop()
	lifetime := time.NewTimer(h.opts.MaxLifetime)
	defer lifetime.Stop()

	for {
		select {
		case <-ctx.Done():
			return // the browser closed or the connection broke

		case <-sub.Done():
			switch err := sub.Err(); {
			case errors.Is(err, ErrSlowSubscriber):
				conn.Close(websocket.StatusTryAgainLater, "too slow, reconnect")
			case errors.Is(err, ErrHubClosed):
				conn.Close(websocket.StatusGoingAway, "server shutting down")
			}
			return

		case <-lifetime.C:
			conn.Close(websocket.StatusGoingAway, "reconnect")
			return

		case msg := <-sub.Messages():
			if err := h.write(ctx, conn, msg); err != nil {
				return
			}

		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, h.opts.WriteTimeout)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (h *Handler) write(ctx context.Context, conn *websocket.Conn, msg []byte) error {
	wctx, cancel := context.WithTimeout(ctx, h.opts.WriteTimeout)
	defer cancel()
	err := conn.Write(wctx, websocket.MessageText, msg)
	if err != nil && ctx.Err() == nil {
		log.Printf("realtime: writing to a socket: %v", err)
	}
	return err
}
