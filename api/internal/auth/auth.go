// Package auth has company sign-up, login with sessions and the functions that
// tell who makes each request.
//
// How it all fits together:
//
//	browser --cookie--> Middleware.Require --context--> handler of any module
//	                    (validates the session)          (auth.OrgID, auth.UserID...)
//
// The middleware is the only one that reads the cookie. The handlers of the
// other modules never touch cookies or tokens: they ask this package who the
// user is, and this package takes it out of the request's context.
package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// Roles that exist (the same as the CHECK on the users table).
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
)

// ErrNoOrganization is returned when it is unknown which organization the
// request belongs to.
var ErrNoOrganization = errors.New("it is unknown which organization the request belongs to")

// ErrNoSession is returned when the request does not carry a signed-in user
// (for example, it came only with the X-Org-ID header in dev mode).
var ErrNoSession = errors.New("there is no signed-in user")

// Session is what the middleware leaves in the context of each request.
type Session struct {
	UserID uuid.UUID // uuid.Nil if the request came only with X-Org-ID (dev mode)
	OrgID  uuid.UUID
	Role   string     // "admin" or "operator"
	SiteID *uuid.UUID // nil for an admin of every site
}

// sessionKey is the key we store the Session under in the context.
// It is a private, unexported type: that way no other package can overwrite or
// read that value by accident using the same key.
type sessionKey struct{}

// WithSession returns a context that carries the session.
//
// In production only the middleware calls it. It also helps in other modules'
// tests to simulate a user without logging in:
//
//	r = r.WithContext(auth.WithSession(r.Context(), auth.Session{...}))
func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, s)
}

// SessionFrom takes the session out of the context. ok is false if there is none.
func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(Session)
	return s, ok
}

// OrgID says which organization the request belongs to.
//
// The signature is the same as before login existed, so handlers did not
// change. What changed is where the value comes from: now from the context the
// middleware fills (with the session, or with the X-Org-ID header in dev mode only).
func OrgID(r *http.Request) (uuid.UUID, error) {
	s, ok := SessionFrom(r.Context())
	if !ok || s.OrgID == uuid.Nil {
		return uuid.Nil, ErrNoOrganization
	}
	return s.OrgID, nil
}

// UserID says which user makes the request. The movements module, for
// example, needs it to fill user_id.
func UserID(r *http.Request) (uuid.UUID, error) {
	s, ok := SessionFrom(r.Context())
	if !ok || s.UserID == uuid.Nil {
		return uuid.Nil, ErrNoSession
	}
	return s.UserID, nil
}

// Role returns the user's role ("admin" or "operator").
func Role(r *http.Request) (string, error) {
	s, ok := SessionFrom(r.Context())
	if !ok || s.UserID == uuid.Nil {
		return "", ErrNoSession
	}
	return s.Role, nil
}

// SiteID returns the user's site. nil means "every site" (an admin without a
// fixed site). An operator always has a site: the database requires it.
func SiteID(r *http.Request) (*uuid.UUID, error) {
	s, ok := SessionFrom(r.Context())
	if !ok || s.UserID == uuid.Nil {
		return nil, ErrNoSession
	}
	return s.SiteID, nil
}
