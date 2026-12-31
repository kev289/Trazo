// HTTP layer of the sites module: reads the request, calls the service and responds with JSON.
package sites

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /sites", h.list)
	mux.HandleFunc("POST /sites", auth.RequireRole(auth.RoleAdmin, h.create))
	mux.HandleFunc("PUT /sites/{id}", auth.RequireRole(auth.RoleAdmin, h.rename))
	mux.HandleFunc("POST /sites/{id}/deactivate", auth.RequireRole(auth.RoleAdmin, h.deactivate))
	mux.HandleFunc("POST /sites/{id}/activate", auth.RequireRole(auth.RoleAdmin, h.activate))
}

// GET /sites (only active ones) or GET /sites?include_inactive=true (all)
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	orgID, err := auth.OrgID(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "no_organization", err.Error())
		return
	}
	includeInactive := r.URL.Query().Get("include_inactive") == "true"
	sites, err := h.svc.List(r.Context(), orgID, includeInactive)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"sites": sites})
}

// POST /sites
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context()) // RequireRole already checked it exists
	var in SiteInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	site, err := h.svc.Create(r.Context(), session.OrgID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	w.Header().Set("Location", "/sites/"+site.ID.String())
	httpjson.Write(w, http.StatusCreated, site)
}

// PUT /sites/{id}
func (h *Handler) rename(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	var in SiteInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	site, err := h.svc.Rename(r.Context(), session.OrgID, id, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, site)
}

// POST /sites/{id}/deactivate
func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	site, err := h.svc.Deactivate(r.Context(), session.OrgID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, site)
}

// POST /sites/{id}/activate
func (h *Handler) activate(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	site, err := h.svc.Activate(r.Context(), session.OrgID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, site)
}

func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	var hasUsers *HasUsersError
	var hasStock *HasStockError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Code:    "invalid_input",
			Message: "some fields have problems",
			Details: valErr.Fields,
		})
	case errors.As(err, &hasUsers):
		httpjson.Write(w, http.StatusConflict, httpjson.Error{
			Code:    "site_has_users",
			Message: err.Error(),
			Details: map[string]string{"users": strconv.FormatInt(hasUsers.Users, 10)},
		})
	case errors.As(err, &hasStock):
		httpjson.Write(w, http.StatusConflict, httpjson.Error{
			Code:    "site_has_stock",
			Message: err.Error(),
			Details: map[string]string{"quantity": fmt.Sprint(hasStock.Quantity)},
		})
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrDuplicateName):
		httpjson.WriteError(w, http.StatusConflict, "duplicate_site", err.Error())
	case errors.Is(err, ErrLastActive):
		httpjson.WriteError(w, http.StatusConflict, "last_active_site", err.Error())
	default:
		log.Printf("sites: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}

func idFrom(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return uuid.Nil, false
	}
	return id, true
}
