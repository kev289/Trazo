package invitations

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/clientip"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
	"github.com/kev289/trazo/api/internal/platform/ratelimit"
)

// Opening an invitation link is limited per IP, on top of the token's 128
// bits, so nobody can try tokens in a loop.
var linkRule = ratelimit.Rule{Bucket: "invitation_ip", Max: 30, Window: 15 * time.Minute}

type Handler struct {
	svc          *Service
	limits       ratelimit.Hitter
	ip           clientip.Resolver
	secureCookie bool
}

func NewHandler(svc *Service, limits ratelimit.Hitter, ip clientip.Resolver, secureCookie bool) *Handler {
	return &Handler{svc: svc, limits: limits, ip: ip, secureCookie: secureCookie}
}

// Register adds the admin routes (protected) and the two routes of the link
// (public: whoever opens it has no session yet).
func (h *Handler) Register(public, protected *http.ServeMux) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return auth.RequireRole(auth.RoleAdmin, fn) }
	protected.HandleFunc("GET /invitations", admin(h.list))
	protected.HandleFunc("POST /invitations", admin(h.create))
	protected.HandleFunc("DELETE /invitations/{id}", admin(h.revoke))
	public.HandleFunc("GET /auth/invitations/{token}", h.limited(h.preview))
	public.HandleFunc("POST /auth/invitations/{token}/accept", h.limited(h.accept))
}

func (h *Handler) limited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, err := h.limits.Hit(r.Context(), linkRule, h.ip.IP(r))
		if err != nil {
			log.Printf("invitations: counting: %v", err)
		}
		if !res.Allowed {
			ratelimit.TooMany(w, res, "too_many_requests", "too many requests, wait a moment")
			return
		}
		next(w, r)
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	s, _ := auth.SessionFrom(r.Context())
	list, err := h.svc.List(r.Context(), s.OrgID)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"invitations": list})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	s, _ := auth.SessionFrom(r.Context())
	var in Input
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	created, err := h.svc.Create(r.Context(), s.OrgID, s.UserID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store") // the link is a secret
	httpjson.Write(w, http.StatusCreated, created)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	s, _ := auth.SessionFrom(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		respondError(w, ErrNotFound)
		return
	}
	if err := h.svc.Revoke(r.Context(), s.OrgID, id); err != nil {
		respondError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.Preview(r.Context(), r.PathValue("token"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, p)
}

func (h *Handler) accept(w http.ResponseWriter, r *http.Request) {
	var in AcceptInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	session, profile, err := h.svc.Accept(r.Context(), r.PathValue("token"), in, auth.Client{IP: h.ip.IP(r), UserAgent: r.UserAgent()})
	if err != nil {
		respondError(w, err)
		return
	}
	auth.WriteSessionCookie(w, session, h.secureCookie)
	httpjson.Write(w, http.StatusCreated, profile)
}

func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{Code: "invalid_input", Message: "some fields have problems", Details: valErr.Fields})
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "invitation_not_found", err.Error())
	case errors.Is(err, ErrUnusable):
		httpjson.WriteError(w, http.StatusNotFound, "invitation_unusable", err.Error())
	case errors.Is(err, ErrPendingInvite):
		httpjson.WriteError(w, http.StatusConflict, "invitation_pending", err.Error())
	case errors.Is(err, auth.ErrEmailInUse):
		httpjson.WriteError(w, http.StatusConflict, "email_in_use", err.Error())
	case errors.Is(err, ErrSiteNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "site_not_found", err.Error())
	case errors.Is(err, ErrSiteInactive):
		httpjson.WriteError(w, http.StatusConflict, "site_inactive", err.Error())
	default:
		log.Printf("invitations: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
