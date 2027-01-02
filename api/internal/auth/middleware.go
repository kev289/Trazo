package auth

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// cookieName is the name of the session cookie.
const cookieName = "trazo_session"

// cookies builds the session cookie the same way at login, sign-up and logout.
type cookies struct {
	secure bool // Secure: only travels over HTTPS. Off only in dev mode.
}

// set stores the token in the browser.
//   - HttpOnly: the page's JavaScript cannot read it. If someone manages to
//     inject a script into the page (XSS), the token still cannot be stolen.
//   - Secure: the browser only sends it over HTTPS.
//   - SameSite=Lax: the browser does not send it on POST requests that come
//     from other sites. That stops CSRF (a foreign page that makes your
//     browser send a POST to Trazo with your session).
//   - MaxAge: until the session expires on the server. When the session is
//     renewed, the middleware renews the cookie too.
func (c cookies) set(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   max(int(time.Until(expires).Seconds()), 1),
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// clear tells the browser to drop the cookie (negative MaxAge).
func (c cookies) clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// WriteSessionCookie leaves a session open in the browser, for the modules
// that start one outside this package (accepting an invitation).
func WriteSessionCookie(w http.ResponseWriter, s NewSession, secure bool) {
	cookies{secure: secure}.set(w, s.Token, s.Expires)
}

// tokenFrom reads the token from the cookie; "" if there is none.
func tokenFrom(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// Middleware protects the routes that need a session.
type Middleware struct {
	svc     *Service
	devMode bool
	cookies cookies
}

// NewMiddleware builds the middleware. devMode = true accepts the X-Org-ID
// header on requests without a session (for development only; see config.DevMode).
func NewMiddleware(svc *Service, devMode bool) *Middleware {
	return &Middleware{svc: svc, devMode: devMode, cookies: cookies{secure: !devMode}}
}

// Require wraps a handler: it only lets through requests with a valid session
// and puts the Session in the context. Without a session it responds 401.
//
// A middleware in Go is just a function that receives an http.Handler and
// returns another one that does something before (or after) calling the original.
func (m *Middleware) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := tokenFrom(r); token != "" {
			session, renewed, err := m.svc.SessionFromToken(r.Context(), token)
			switch {
			case err == nil:
				if renewed != nil {
					m.cookies.set(w, token, *renewed)
				}
				// r.WithContext makes a copy of the request with the new
				// context; the handlers further on receive it with the session.
				next.ServeHTTP(w, r.WithContext(WithSession(r.Context(), session)))
				return
			case !errors.Is(err, errInvalidSession):
				log.Printf("auth: reading session: %v", err)
				httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
				return
			}
			// Expired or fake token: carry on below as if there were no session.
		}

		// Dev mode: the temporary header from before login existed. In
		// production devMode is false and this block never runs.
		if m.devMode {
			if orgID, err := uuid.Parse(r.Header.Get("X-Org-ID")); err == nil {
				next.ServeHTTP(w, r.WithContext(WithSession(r.Context(), Session{OrgID: orgID})))
				return
			}
		}

		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", "sign in to continue")
	})
}

// RequireRole only lets through users with that role; everyone else gets 403.
// It goes inside Require: by the time it runs, the session is already in the context.
//
//	mux.HandleFunc("GET /users", auth.RequireRole(auth.RoleAdmin, h.list))
//
// 401 = "I don't know who you are" (no session). 403 = "I know who you are,
// but you cannot do this".
func RequireRole(role string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := SessionFrom(r.Context())
		if !ok || s.UserID == uuid.Nil {
			httpjson.WriteError(w, http.StatusUnauthorized, "no_session", "sign in to continue")
			return
		}
		if s.Role != role {
			httpjson.WriteError(w, http.StatusForbidden, "forbidden", "your role does not allow this action")
			return
		}
		next(w, r)
	}
}
