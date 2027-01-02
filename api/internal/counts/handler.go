// HTTP layer of the physical counts.
package counts

import (
	"errors"
	"log"
	"net/http"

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

// Register adds the routes. Opening, confirming and cancelling are for
// admins; listing and counting are also for the operators of the site.
func (h *Handler) Register(mux *http.ServeMux) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return auth.RequireRole(auth.RoleAdmin, fn) }
	mux.HandleFunc("GET /counts", h.list)
	mux.HandleFunc("POST /counts", admin(h.create))
	mux.HandleFunc("GET /counts/{id}", h.get)
	mux.HandleFunc("PUT /counts/{id}/lines/{line_id}", h.setLine)
	mux.HandleFunc("POST /counts/{id}/lines", h.scan)
	mux.HandleFunc("POST /counts/{id}/confirm", admin(h.confirm))
	mux.HandleFunc("POST /counts/{id}/cancel", admin(h.cancel))
}

// actor reads who asks. Counting keeps who counted, so a real user is needed.
func actor(w http.ResponseWriter, r *http.Request) (uuid.UUID, Actor, bool) {
	s, ok := auth.SessionFrom(r.Context())
	if !ok || s.UserID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", auth.ErrNoSession.Error())
		return uuid.Nil, Actor{}, false
	}
	return s.OrgID, Actor{UserID: s.UserID, Role: s.Role, SiteID: s.SiteID}, true
}

func pathID(w http.ResponseWriter, r *http.Request, name string, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		respondError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	orgID, a, ok := actor(w, r)
	if !ok {
		return
	}
	f := Filter{Status: r.URL.Query().Get("status")}
	if v := r.URL.Query().Get("site_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			respondError(w, &ValidationError{Fields: map[string]string{"site_id": "invalid_id"}})
			return
		}
		f.SiteID = &id
	}
	list, err := h.svc.List(r.Context(), orgID, a, f)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"counts": list})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	orgID, a, ok := actor(w, r)
	if !ok {
		return
	}
	var in CreateInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := h.svc.Create(r.Context(), orgID, a, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, c)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	orgID, a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	c, err := h.svc.Get(r.Context(), orgID, a, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, c)
}

func (h *Handler) setLine(w http.ResponseWriter, r *http.Request) {
	orgID, a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	lineID, ok := pathID(w, r, "line_id", ErrLineNotFound)
	if !ok {
		return
	}
	var in LineInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := h.svc.SetLine(r.Context(), orgID, a, id, lineID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, c)
}

func (h *Handler) scan(w http.ResponseWriter, r *http.Request) {
	orgID, a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	var in ScanInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := h.svc.Scan(r.Context(), orgID, a, id, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, c)
}

func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) {
	orgID, a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	var in ConfirmInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := h.svc.Confirm(r.Context(), orgID, a.UserID, id, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, c)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	orgID, a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	c, err := h.svc.Cancel(r.Context(), orgID, a.UserID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, c)
}

func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	var open *OpenCountError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{Code: "invalid_input", Message: "some fields have problems", Details: valErr.Fields})
	case errors.As(err, &open):
		httpjson.Write(w, http.StatusConflict, httpjson.Error{Code: "count_open", Message: err.Error(), Details: map[string]string{"count_id": open.CountID.String()}})
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "count_not_found", err.Error())
	case errors.Is(err, ErrLineNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "count_line_not_found", err.Error())
	case errors.Is(err, ErrProductNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "product_not_found", err.Error())
	case errors.Is(err, ErrSiteNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "site_not_found", err.Error())
	case errors.Is(err, ErrCategoryNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "category_not_found", err.Error())
	case errors.Is(err, ErrSiteInactive):
		httpjson.WriteError(w, http.StatusConflict, "site_inactive", err.Error())
	case errors.Is(err, ErrSiteNotAllowed):
		httpjson.WriteError(w, http.StatusForbidden, "site_not_allowed", err.Error())
	case errors.Is(err, ErrClosed):
		httpjson.WriteError(w, http.StatusConflict, "count_closed", err.Error())
	case errors.Is(err, ErrStockChanged):
		httpjson.WriteError(w, http.StatusConflict, "count_stock_changed", err.Error())
	default:
		log.Printf("counts: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
