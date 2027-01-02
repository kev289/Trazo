// HTTP layer of the auth module: sign-up, login, logout, GET /me, the
// password change and the sign-in log.
package auth

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/platform/clientip"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// Handler exposes the auth routes.
type Handler struct {
	svc      *Service
	cookies  cookies
	ip       clientip.Resolver
	signupOn bool
}

// Options of the handler. SecureCookie must be true in production; IP says
// how to read the client's address (behind a proxy or not).
//
// SignupEnabled opens POST /auth/signup, where anyone creates a company. In
// production it stays off: companies are created from the platform console
// and people come in by invitation.
type Options struct {
	SecureCookie  bool
	IP            clientip.Resolver
	SignupEnabled bool
}

func NewHandler(svc *Service, opts Options) *Handler {
	return &Handler{svc: svc, cookies: cookies{secure: opts.SecureCookie}, ip: opts.IP, signupOn: opts.SignupEnabled}
}

func (h *Handler) client(r *http.Request) Client {
	return Client{IP: h.ip.IP(r), UserAgent: r.UserAgent()}
}

// Register adds the routes. They go in two muxes:
//   - public: can be called without a session (sign-up, login, logout).
//   - protected: goes through Middleware.Require first (GET /me).
func (h *Handler) Register(public, protected *http.ServeMux) {
	public.HandleFunc("GET /auth/config", h.config)
	public.HandleFunc("POST /auth/signup", h.signup)
	public.HandleFunc("POST /auth/login", h.login)
	// Logout is public on purpose: it has to work even if the session already
	// expired, so the browser still drops the cookie.
	public.HandleFunc("POST /auth/logout", h.logout)
	protected.HandleFunc("GET /me", h.me)
	protected.HandleFunc("POST /me/password", h.changePassword)
	protected.HandleFunc("POST /auth/logout-all", h.logoutAll)
	protected.HandleFunc("GET /security/events", RequireRole(RoleAdmin, h.events))
	protected.HandleFunc("GET /organization/support", RequireRole(RoleAdmin, h.supportAccess))
	protected.HandleFunc("PUT /organization/support", RequireRole(RoleAdmin, h.setSupportAccess))
}

// GET /auth/config: what the sign-in screens need to know before a session,
// such as whether sign-up is open.
func (h *Handler) config(w http.ResponseWriter, r *http.Request) {
	httpjson.Write(w, http.StatusOK, map[string]any{"signup_enabled": h.signupOn})
}

// POST /auth/signup
func (h *Handler) signup(w http.ResponseWriter, r *http.Request) {
	if !h.signupOn {
		httpjson.WriteError(w, http.StatusForbidden, "signup_closed", "sign-up is closed; ask your company's admin for an invitation")
		return
	}
	var in SignupInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	session, profile, err := h.svc.Signup(r.Context(), in, h.client(r))
	if err != nil {
		respondError(w, err)
		return
	}
	h.cookies.set(w, session.Token, session.Expires)
	httpjson.Write(w, http.StatusCreated, profile)
}

// POST /auth/login
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in LoginInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	session, profile, err := h.svc.Login(r.Context(), in, h.client(r))
	if err != nil {
		respondError(w, err)
		return
	}
	h.cookies.set(w, session.Token, session.Expires)
	httpjson.Write(w, http.StatusOK, profile)
}

// POST /auth/logout
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if token := tokenFrom(r); token != "" {
		if err := h.svc.Logout(r.Context(), token); err != nil {
			respondError(w, err)
			return
		}
	}
	h.cookies.clear(w)
	w.WriteHeader(http.StatusNoContent) // 204: it worked and there is nothing to return
}

// GET /me
func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	session, ok := SessionFrom(r.Context())
	if !ok || session.UserID == uuid.Nil {
		// It came only with X-Org-ID (dev mode): there is no user to show.
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", ErrNoSession.Error())
		return
	}
	profile, err := h.svc.Profile(r.Context(), session)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, profile)
}

// POST /me/password: changes the password and closes the user's other sessions.
func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	session, ok := SessionFrom(r.Context())
	if !ok || session.UserID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", ErrNoSession.Error())
		return
	}
	var in PasswordInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := h.svc.ChangePassword(r.Context(), session, tokenFrom(r), in, h.client(r)); err != nil {
		respondError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /auth/logout-all: signs the user out on every device, this one too.
func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	session, ok := SessionFrom(r.Context())
	if !ok || session.UserID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", ErrNoSession.Error())
		return
	}
	if err := h.svc.LogoutAll(r.Context(), session, h.client(r)); err != nil {
		respondError(w, err)
		return
	}
	h.cookies.clear(w)
	w.WriteHeader(http.StatusNoContent)
}

// GET /security/events: the organization's sign-in log (admins).
func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	session, _ := SessionFrom(r.Context())
	events, err := h.svc.Events(r.Context(), session.OrgID)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"events": events})
}

// GET /organization/support: until when Trazo's support may look (admins).
func (h *Handler) supportAccess(w http.ResponseWriter, r *http.Request) {
	session, _ := SessionFrom(r.Context())
	until, err := h.svc.SupportAccess(r.Context(), session.OrgID)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"until": until})
}

// PUT /organization/support {"days": 7}: allows Trazo's support for that many
// days; 0 takes it back.
func (h *Handler) setSupportAccess(w http.ResponseWriter, r *http.Request) {
	session, _ := SessionFrom(r.Context())
	var in struct {
		Days int `json:"days"`
	}
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	until, err := h.svc.SetSupportAccess(r.Context(), session, in.Days, h.client(r))
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"until": until})
}

// respondError turns the module's errors into HTTP codes.
func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	var attemptsErr *TooManyAttemptsError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Code:    "invalid_input",
			Message: "some fields have problems",
			Details: valErr.Fields,
		})
	case errors.Is(err, ErrInvalidCredentials):
		httpjson.WriteError(w, http.StatusUnauthorized, "invalid_credentials", err.Error())
	case errors.As(err, &attemptsErr):
		// Retry-After tells the client how many seconds to wait.
		w.Header().Set("Retry-After", strconv.Itoa(int(attemptsErr.Wait.Seconds())+1))
		httpjson.WriteError(w, http.StatusTooManyRequests, "too_many_attempts", err.Error())
	case errors.Is(err, errInvalidSession):
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", "sign in to continue")
	case errors.Is(err, ErrOrgSuspended):
		httpjson.WriteError(w, http.StatusForbidden, "organization_suspended", err.Error())
	case errors.Is(err, ErrEmailInUse):
		httpjson.WriteError(w, http.StatusConflict, "email_in_use", err.Error())
	default:
		log.Printf("auth: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
