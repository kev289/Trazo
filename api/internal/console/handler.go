package console

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/clientip"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// The console's cookie: a different name from the companies' session, so a
// browser can hold both and neither opens the other.
const cookieName = "trazo_console"

type Handler struct {
	svc    *Service
	ip     clientip.Resolver
	secure bool
}

func NewHandler(svc *Service, ip clientip.Resolver, secureCookie bool) *Handler {
	return &Handler{svc: svc, ip: ip, secure: secureCookie}
}

// Register adds the console's routes to the public mux: they do not go
// through the companies' session middleware, but through h.require.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /console/auth/login", h.login)
	mux.HandleFunc("POST /console/auth/logout", h.logout)
	mux.HandleFunc("GET /console/me", h.require(h.me))
	mux.HandleFunc("GET /console/orgs", h.require(h.orgs))
	mux.HandleFunc("POST /console/orgs", h.require(h.createOrg))
	mux.HandleFunc("GET /console/orgs/{id}", h.require(h.org))
	mux.HandleFunc("POST /console/orgs/{id}/suspend", h.require(h.status(true)))
	mux.HandleFunc("POST /console/orgs/{id}/reactivate", h.require(h.status(false)))
	mux.HandleFunc("PUT /console/orgs/{id}/plan", h.require(h.plan))
	mux.HandleFunc("POST /console/orgs/{id}/admins", h.require(h.inviteAdmin))
	mux.HandleFunc("GET /console/events", h.require(h.events))
}

type adminKey struct{}

func adminFrom(ctx context.Context) Admin {
	a, _ := ctx.Value(adminKey{}).(Admin)
	return a
}

func (h *Handler) client(r *http.Request) auth.Client {
	return auth.Client{IP: h.ip.IP(r), UserAgent: r.UserAgent()}
}

func (h *Handler) setCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: max(int(time.Until(expires).Seconds()), 1),
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode})
}

// require only lets through a valid console session.
func (h *Handler) require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil || c.Value == "" {
			httpjson.WriteError(w, http.StatusUnauthorized, "no_console_session", ErrNoSession.Error())
			return
		}
		admin, renewed, err := h.svc.Session(r.Context(), c.Value)
		switch {
		case errors.Is(err, ErrNoSession):
			httpjson.WriteError(w, http.StatusUnauthorized, "no_console_session", err.Error())
			return
		case err != nil:
			respondError(w, err)
			return
		}
		if renewed != nil {
			h.setCookie(w, c.Value, *renewed)
		}
		w.Header().Set("Cache-Control", "no-store")
		next(w, r.WithContext(context.WithValue(r.Context(), adminKey{}, admin)))
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	session, admin, err := h.svc.Login(r.Context(), in.Email, in.Password, h.client(r))
	if err != nil {
		respondError(w, err)
		return
	}
	h.setCookie(w, session.Token, session.Expires)
	httpjson.Write(w, http.StatusOK, admin)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		if err := h.svc.Logout(r.Context(), c.Value); err != nil {
			respondError(w, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	httpjson.Write(w, http.StatusOK, adminFrom(r.Context()))
}

func (h *Handler) orgs(w http.ResponseWriter, r *http.Request) {
	orgs, err := h.svc.Orgs(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"organizations": orgs, "plans": Plans})
}

func (h *Handler) org(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		respondError(w, ErrNotFound)
		return
	}
	d, err := h.svc.Org(r.Context(), id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, d)
}

func (h *Handler) createOrg(w http.ResponseWriter, r *http.Request) {
	var in NewOrgInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	res, err := h.svc.CreateOrg(r.Context(), adminFrom(r.Context()), in, h.client(r))
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, res)
}

func (h *Handler) inviteAdmin(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		respondError(w, ErrNotFound)
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	res, err := h.svc.InviteAdmin(r.Context(), adminFrom(r.Context()), id, in.Email, h.client(r))
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, res)
}

func (h *Handler) status(suspend bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			respondError(w, ErrNotFound)
			return
		}
		d, err := h.svc.SetStatus(r.Context(), adminFrom(r.Context()), id, suspend, h.client(r))
		if err != nil {
			respondError(w, err)
			return
		}
		httpjson.Write(w, http.StatusOK, d)
	}
}

func (h *Handler) plan(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		respondError(w, ErrNotFound)
		return
	}
	var in struct {
		Plan string `json:"plan"`
	}
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	d, err := h.svc.SetPlan(r.Context(), adminFrom(r.Context()), id, in.Plan, h.client(r))
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, d)
}

func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	events, err := h.svc.Events(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"events": events})
}

func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	var attempts *TooManyAttemptsError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{Code: "invalid_input", Message: "some fields have problems", Details: valErr.Fields})
	case errors.As(err, &attempts):
		w.Header().Set("Retry-After", strconv.Itoa(int(attempts.Wait.Seconds())+1))
		httpjson.WriteError(w, http.StatusTooManyRequests, "too_many_attempts", err.Error())
	case errors.Is(err, ErrInvalidCredentials):
		httpjson.WriteError(w, http.StatusUnauthorized, "invalid_credentials", err.Error())
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "organization_not_found", err.Error())
	case errors.Is(err, ErrNoChange):
		httpjson.WriteError(w, http.StatusConflict, "organization_status_unchanged", err.Error())
	case errors.Is(err, ErrPendingInvite):
		httpjson.WriteError(w, http.StatusConflict, "invitation_pending", err.Error())
	case errors.Is(err, auth.ErrEmailInUse):
		httpjson.WriteError(w, http.StatusConflict, "email_in_use", err.Error())
	default:
		log.Printf("console: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
