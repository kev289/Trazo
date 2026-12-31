// HTTP layer of the auth module: sign-up, login, logout and GET /me.
package auth

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// Handler exposes the auth routes.
type Handler struct {
	svc     *Service
	cookies cookies
}

// NewHandler builds the handler. secureCookie must be true in production.
func NewHandler(svc *Service, secureCookie bool) *Handler {
	return &Handler{svc: svc, cookies: cookies{secure: secureCookie}}
}

// Register adds the routes. They go in two muxes:
//   - public: can be called without a session (sign-up, login, logout).
//   - protected: goes through Middleware.Require first (GET /me).
func (h *Handler) Register(public, protected *http.ServeMux) {
	public.HandleFunc("POST /auth/signup", h.signup)
	public.HandleFunc("POST /auth/login", h.login)
	// Logout is public on purpose: it has to work even if the session already
	// expired, so the browser still drops the cookie.
	public.HandleFunc("POST /auth/logout", h.logout)
	protected.HandleFunc("GET /me", h.me)
}

// POST /auth/signup
func (h *Handler) signup(w http.ResponseWriter, r *http.Request) {
	var in SignupInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	token, profile, err := h.svc.Signup(r.Context(), in)
	if err != nil {
		respondError(w, err)
		return
	}
	h.cookies.set(w, token, sessionDuration)
	httpjson.Write(w, http.StatusCreated, profile)
}

// POST /auth/login
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in LoginInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	token, profile, err := h.svc.Login(r.Context(), in)
	if err != nil {
		respondError(w, err)
		return
	}
	h.cookies.set(w, token, sessionDuration)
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
	case errors.Is(err, ErrEmailInUse):
		httpjson.WriteError(w, http.StatusConflict, "email_in_use", err.Error())
	default:
		log.Printf("auth: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
